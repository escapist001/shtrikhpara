package studioserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/escapist001/shtrikhpara/internal/studio"
)

var (
	errNotFound = errors.New("project or release not found")
	errInvalid  = errors.New("invalid request")
	errBlocked  = errors.New("release blocked")
)

type conflict struct {
	Message string
	Version int64
}

func (e *conflict) Error() string { return e.Message }

type ReleaseInput struct {
	From           string `json:"from"`
	To             string `json:"to"`
	Version        int64  `json:"version"`
	IdempotencyKey string `json:"idempotencyKey"`
}

type RestoreInput struct {
	Version  int64  `json:"version"`
	Revision string `json:"revision"`
}

type Release struct {
	studio.ReleaseSummary
	Manifest json.RawMessage `json:"manifest"`
}

type storedRelease struct {
	studio.ReleaseSummary
	ManifestBlob string
	BundleBlob   string
}

type replay struct {
	Signature string
	Result    string
}

type AuditEvent struct {
	At        time.Time                 `json:"at"`
	Actor     string                    `json:"actor"`
	Action    string                    `json:"action"`
	Version   int64                     `json:"version"`
	Release   string                    `json:"release,omitempty"`
	Revision  string                    `json:"revision,omitempty"`
	Decisions map[string]DecisionChange `json:"decisions,omitempty"`
}

type DecisionChange struct {
	Before *studio.Decision `json:"before,omitempty"`
	After  *studio.Decision `json:"after,omitempty"`
}

type projectRecord struct {
	Project  studio.Project
	Assets   map[string]string
	Releases map[string]storedRelease
	Requests map[string]replay
	History  []AuditEvent
}

type blobStore interface {
	getBlob(context.Context, string) ([]byte, error)
	putBlob(context.Context, []byte) (string, error)
}

type repository interface {
	blobStore
	read(context.Context, string) (*projectRecord, error)
	list(context.Context) ([]*projectRecord, error)
	transact(context.Context, string, func(*projectRecord, blobStore) error) error
	close()
}

type Store struct{ repository repository }

func (s *Store) Close() { s.repository.close() }

func (s *Store) List(ctx context.Context) ([]studio.Project, error) {
	records, err := s.repository.list(ctx)
	if err != nil {
		return nil, err
	}
	projects := make([]studio.Project, 0, len(records))
	for _, record := range records {
		project, err := record.hydrate(ctx, s.repository)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	slices.SortFunc(projects, func(a, b studio.Project) int { return strings.Compare(a.ID, b.ID) })
	return projects, nil
}

func (s *Store) Get(ctx context.Context, id string) (studio.Project, error) {
	record, err := s.repository.read(ctx, id)
	if err != nil {
		return studio.Project{}, err
	}
	return record.hydrate(ctx, s.repository)
}

func (s *Store) History(ctx context.Context, id string) ([]AuditEvent, error) {
	record, err := s.repository.read(ctx, id)
	if err != nil {
		return nil, err
	}
	return record.History, nil
}

func (s *Store) Save(ctx context.Context, project studio.Project, key string) (studio.Project, error) {
	if err := project.Validate(); err != nil {
		return studio.Project{}, fmt.Errorf("%w: %w", errInvalid, err)
	}
	if len(key) > 200 {
		return studio.Project{}, fmt.Errorf("%w: idempotency key is too long", errInvalid)
	}
	var saved studio.Project
	err := s.repository.transact(ctx, project.ID, func(record *projectRecord, blobs blobStore) error {
		request := "save:" + key
		var signature string
		if key != "" {
			data, err := json.Marshal(project)
			if err != nil {
				return err
			}
			signature = digest(data)
			if past, seen := record.Requests[request]; seen {
				if past.Signature != signature {
					return &conflict{"idempotency key was already used for a different save", record.Project.Version}
				}
				response, err := blobs.getBlob(ctx, past.Result)
				if err != nil {
					return err
				}
				return json.Unmarshal(response, &saved)
			}
		}
		if err := record.checkVersion(project.Version); err != nil {
			return err
		}
		current, err := record.hydrate(ctx, blobs)
		if err != nil {
			return err
		}
		for _, release := range current.Releases {
			for _, id := range []string{release.Previous, release.Revision} {
				frozen, _ := current.Revision(id)
				attempted, exists := project.Revision(id)
				if !exists || !sameRevision(frozen, attempted) {
					return &conflict{fmt.Sprintf("released revision %s is immutable", id), record.Project.Version}
				}
			}
		}
		project.Version++
		project.Releases = current.Releases
		if project.Revisions == nil {
			project.Revisions = []studio.Revision{}
		}
		if project.Decisions == nil {
			project.Decisions = map[string]studio.Decision{}
		}
		if err := record.persist(ctx, blobs, project); err != nil {
			return err
		}
		record.addEvent("save", "", "", changedDecisions(current.Decisions, project.Decisions))
		saved = project
		if key != "" {
			data, err := json.Marshal(saved)
			if err != nil {
				return err
			}
			blob, err := blobs.putBlob(ctx, data)
			if err != nil {
				return err
			}
			record.recordRequest(request, replay{signature, blob})
		}
		return nil
	})
	return saved, err
}

func sameRevision(a, b studio.Revision) bool {
	normalize := func(revision studio.Revision) studio.Revision {
		revision.BOM = append([]studio.Part{}, revision.BOM...)
		revision.Steps = append([]studio.Step{}, revision.Steps...)
		revision.Occurrences = append([]studio.Occurrence{}, revision.Occurrences...)
		revision.Assets = append([]studio.Asset{}, revision.Assets...)
		for i := range revision.Steps {
			revision.Steps[i].After = append([]string{}, revision.Steps[i].After...)
			revision.Steps[i].Occurrences = append([]string{}, revision.Steps[i].Occurrences...)
		}
		return revision
	}
	return reflect.DeepEqual(normalize(a), normalize(b))
}

func (s *Store) CreateRelease(ctx context.Context, id string, input ReleaseInput) (Release, error) {
	if !studio.SafeID(input.From) || !studio.SafeID(input.To) || input.Version < 1 || strings.TrimSpace(input.IdempotencyKey) == "" || len(input.IdempotencyKey) > 200 {
		return Release{}, fmt.Errorf("%w: specify two revision IDs, version and idempotency key", errInvalid)
	}
	data, err := json.Marshal(input)
	if err != nil {
		return Release{}, err
	}
	signature := digest(data)
	var result Release
	err = s.repository.transact(ctx, id, func(record *projectRecord, blobs blobStore) error {
		if record.Project.ID == "" {
			return errNotFound
		}
		request := "release:" + input.IdempotencyKey
		if past, seen := record.Requests[request]; seen {
			if past.Signature != signature {
				return &conflict{"idempotency key was already used for a different release", record.Project.Version}
			}
			stored := record.Releases[past.Result]
			payload, err := blobs.getBlob(ctx, stored.ManifestBlob)
			if err != nil {
				return err
			}
			result = Release{stored.ReleaseSummary, payload}
			return nil
		}
		if err := record.checkVersion(input.Version); err != nil {
			return err
		}
		for _, release := range record.Project.Releases {
			if release.Revision == input.To {
				return &conflict{"revision already released", record.Project.Version}
			}
		}
		project, err := record.hydrate(ctx, blobs)
		if err != nil {
			return err
		}
		manifest, bundle, err := studio.BuildPackage(studio.CompareInput{Project: project, From: input.From, To: input.To})
		if err != nil {
			return fmt.Errorf("%w: %w", errBlocked, err)
		}
		manifestBlob, err := blobs.putBlob(ctx, manifest)
		if err != nil {
			return err
		}
		bundleBlob, err := blobs.putBlob(ctx, bundle)
		if err != nil {
			return err
		}
		release := studio.ReleaseSummary{ID: "v-" + manifestBlob[:24], Revision: input.To, Previous: input.From}
		if record.Releases == nil {
			record.Releases = map[string]storedRelease{}
		}
		record.Releases[release.ID] = storedRelease{release, manifestBlob, bundleBlob}
		record.recordRequest(request, replay{signature, release.ID})
		record.Project.Version++
		record.Project.Releases = append(record.Project.Releases, release)
		record.addEvent("release", release.ID, release.Revision, nil)
		result = Release{release, manifest}
		return nil
	})
	return result, err
}

func (s *Store) GetRelease(ctx context.Context, id, releaseID string) (Release, error) {
	stored, err := s.findRelease(ctx, id, releaseID)
	if err != nil {
		return Release{}, err
	}
	payload, err := s.repository.getBlob(ctx, stored.ManifestBlob)
	return Release{stored.ReleaseSummary, payload}, err
}

func (s *Store) GetBundle(ctx context.Context, id, releaseID string) ([]byte, error) {
	stored, err := s.findRelease(ctx, id, releaseID)
	if err != nil {
		return nil, err
	}
	return s.repository.getBlob(ctx, stored.BundleBlob)
}

func (s *Store) findRelease(ctx context.Context, id, releaseID string) (storedRelease, error) {
	record, err := s.repository.read(ctx, id)
	if err != nil {
		return storedRelease{}, err
	}
	release, exists := record.Releases[releaseID]
	if !exists {
		return storedRelease{}, errNotFound
	}
	return release, nil
}

func (s *Store) Restore(ctx context.Context, id, releaseID string, input RestoreInput) (studio.Project, error) {
	if !studio.SafeID(input.Revision) || input.Version < 1 {
		return studio.Project{}, fmt.Errorf("%w: specify a revision ID and version", errInvalid)
	}
	var project studio.Project
	err := s.repository.transact(ctx, id, func(record *projectRecord, blobs blobStore) error {
		if record.Project.ID == "" {
			return errNotFound
		}
		release, exists := record.Releases[releaseID]
		if !exists {
			return errNotFound
		}
		if err := record.checkVersion(input.Version); err != nil {
			return err
		}
		current, err := record.hydrate(ctx, blobs)
		if err != nil {
			return err
		}
		if _, exists := current.Revision(input.Revision); exists {
			return &conflict{"revision ID already exists", current.Version}
		}
		revision, exists := current.Revision(release.Revision)
		if !exists {
			return errors.New("released revision is missing from storage")
		}
		revision.ID = input.Revision
		current.Revisions = append(current.Revisions, revision)
		current.Version++
		if err := current.Validate(); err != nil {
			return fmt.Errorf("%w: %w", errInvalid, err)
		}
		if err := record.persist(ctx, blobs, current); err != nil {
			return err
		}
		record.addEvent("restore", release.ID, revision.ID, nil)
		project = current
		return nil
	})
	return project, err
}

func (r *projectRecord) checkVersion(version int64) error {
	if r.Project.Version != version {
		return &conflict{"draft version changed; reload before saving", r.Project.Version}
	}
	return nil
}

func (r *projectRecord) recordRequest(key string, value replay) {
	if r.Requests == nil {
		r.Requests = map[string]replay{}
	}
	r.Requests[key] = value
}

func (r *projectRecord) addEvent(action, release, revision string, decisions map[string]DecisionChange) {
	r.History = append(r.History, AuditEvent{At: time.Now().UTC(), Actor: "local-editor", Action: action, Version: r.Project.Version, Release: release, Revision: revision, Decisions: decisions})
}

func (r *projectRecord) hydrate(ctx context.Context, blobs blobStore) (studio.Project, error) {
	project := r.Project
	project.Revisions = slices.Clone(project.Revisions)
	for i := range project.Revisions {
		revision := &project.Revisions[i]
		if source, exists := r.Assets[revision.ID+"/"]; exists {
			data, err := blobs.getBlob(ctx, source)
			if err != nil {
				return studio.Project{}, err
			}
			revision.SourceCSV = string(data)
		}

		revision.Assets = slices.Clone(revision.Assets)
		for j := range revision.Assets {
			asset := &revision.Assets[j]
			digest, exists := r.Assets[revision.ID+"/"+asset.ID]
			if !exists {
				continue
			}
			data, err := blobs.getBlob(ctx, digest)
			if err != nil {
				return studio.Project{}, err
			}
			asset.Data = data
		}
	}
	return project, nil
}

func (r *projectRecord) persist(ctx context.Context, blobs blobStore, project studio.Project) error {
	project.Revisions = slices.Clone(project.Revisions)
	references := map[string]string{}
	for i := range project.Revisions {
		revision := &project.Revisions[i]
		if revision.SourceCSV != "" {
			source, err := blobs.putBlob(ctx, []byte(revision.SourceCSV))
			if err != nil {
				return err
			}
			references[revision.ID+"/"] = source
			revision.SourceCSV = ""
		}

		revision.Assets = slices.Clone(revision.Assets)
		for j := range revision.Assets {
			asset := &revision.Assets[j]
			if len(asset.Data) == 0 {
				continue
			}
			blob, err := blobs.putBlob(ctx, asset.Data)
			if err != nil {
				return err
			}
			references[revision.ID+"/"+asset.ID] = blob
			asset.Data = nil
		}
	}
	r.Assets = references
	r.Project = project
	return nil
}

func changedDecisions(before, after map[string]studio.Decision) map[string]DecisionChange {
	changes := map[string]DecisionChange{}
	for key, earlier := range before {
		if later, exists := after[key]; !exists {
			changes[key] = DecisionChange{Before: &earlier}
		} else if earlier != later {
			changes[key] = DecisionChange{Before: &earlier, After: &later}
		}
	}
	for key, later := range after {
		if _, exists := before[key]; !exists {
			changes[key] = DecisionChange{After: &later}
		}
	}
	return changes
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
