package studio

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strings"
)

const (
	MaxInputBytes = 32 << 20
	MaxAssetBytes = 12 << 20
	maxItems      = 10_000
	maxQuantity   = 1_000_000_000
)

type Project struct {
	ID        string              `json:"id"`
	Title     string              `json:"title"`
	Scene     string              `json:"scene"`
	Version   int64               `json:"version"`
	Revisions []Revision          `json:"revisions"`
	Decisions map[string]Decision `json:"decisions"`
	Releases  []ReleaseSummary    `json:"releases,omitempty"`
}

type Revision struct {
	ID          string       `json:"id"`
	BOM         []Part       `json:"bom"`
	Steps       []Step       `json:"steps"`
	Occurrences []Occurrence `json:"occurrences"`
	Assets      []Asset      `json:"assets,omitempty"`
	SourceCSV   string       `json:"sourceCsv,omitempty"`
}

type Part struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Install  *int   `json:"install,omitempty"`
	Spare    *int   `json:"spare,omitempty"`
}

type Step struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Text          string   `json:"text"`
	SKU           string   `json:"sku"`
	Quantity      int      `json:"quantity"`
	Occurrences   []string `json:"occurrences"`
	Asset         string   `json:"asset,omitempty"`
	Configuration string   `json:"configuration,omitempty"`
	After         []string `json:"after,omitempty"`
}

type Occurrence struct {
	ID            string `json:"id"`
	SKU           string `json:"sku"`
	Label         string `json:"label"`
	Spare         bool   `json:"spare,omitempty"`
	Configuration string `json:"configuration,omitempty"`
}

type Asset struct {
	View          *CameraView `json:"view,omitempty"`
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Configuration string      `json:"configuration,omitempty"`
	Data          []byte      `json:"data,omitempty"`
	SHA256        string      `json:"sha256,omitempty"`
}

type CameraView struct {
	Position Vector3 `json:"position"`
	Target   Vector3 `json:"target"`
	Revision string  `json:"revision"`
	Pose     float64 `json:"pose"`
}

type Vector3 [3]float64

func (v *Vector3) UnmarshalJSON(data []byte) error {
	var coordinates []float64
	if err := json.Unmarshal(data, &coordinates); err != nil {
		return err
	}
	if len(coordinates) != 3 {
		return errors.New("camera vector must contain exactly three coordinates")
	}
	*v = Vector3(coordinates)
	return nil
}

func (view CameraView) valid() bool {
	if !SafeID(view.Revision) || math.IsNaN(view.Pose) || math.IsInf(view.Pose, 0) || view.Pose < 0 {
		return false
	}
	for i := range view.Position {
		if math.IsNaN(view.Position[i]) || math.IsInf(view.Position[i], 0) || math.IsNaN(view.Target[i]) || math.IsInf(view.Target[i], 0) {
			return false
		}
	}
	return true
}

type Decision struct {
	Fingerprint string `json:"fingerprint"`
	Note        string `json:"note"`
}

type CompareInput struct {
	Project Project `json:"project"`
	From    string  `json:"from"`
	To      string  `json:"to"`
}

type ReleaseSummary struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Previous string `json:"previous"`
}

type Issue struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	SKU         string `json:"sku"`
	Step        string `json:"step,omitempty"`
	Occurrence  string `json:"occurrence,omitempty"`
	Asset       string `json:"asset,omitempty"`
	Fingerprint string `json:"fingerprint"`
	Resolved    bool   `json:"resolved"`
	CanDecide   bool   `json:"canDecide"`
	Reopened    bool   `json:"reopened,omitempty"`
}

type Change struct {
	SKU    string `json:"sku"`
	Name   string `json:"name"`
	Before int    `json:"before"`
	After  int    `json:"after"`
	Kind   string `json:"kind"`
}

type Report struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Version int64    `json:"version"`
	Issues  []Issue  `json:"issues"`
	Changes []Change `json:"changes"`
}

var safeID = regexp.MustCompile(`^[[:alnum:]][[:alnum:]_.-]{0,127}$`)

func SafeID(id string) bool { return safeID.MatchString(id) }

func (p Project) Revision(id string) (Revision, bool) {
	for _, revision := range p.Revisions {
		if revision.ID == id {
			return revision, true
		}
	}
	return Revision{}, false
}

func (p Project) Validate() error {
	if !SafeID(p.ID) || strings.TrimSpace(p.Title) == "" || p.Version < 0 {
		return errors.New("project needs a valid id, title and version")
	}
	if len(p.Revisions) > 100 || len(p.Decisions) > maxItems {
		return errors.New("too many revisions or decisions")
	}
	revisions := map[string]bool{}
	totalAssets := 0
	for _, revision := range p.Revisions {
		if !SafeID(revision.ID) || revisions[revision.ID] {
			return fmt.Errorf("invalid or duplicate revision %q", revision.ID)
		}
		revisions[revision.ID] = true
		if err := revision.validate(); err != nil {
			return fmt.Errorf("revision %s: %w", revision.ID, err)
		}
		for _, asset := range revision.Assets {
			totalAssets += len(asset.Data)
			if totalAssets > MaxInputBytes {
				return errors.New("project assets exceed total size limit")
			}
		}
	}
	for id, decision := range p.Decisions {
		if id == "" || len(id) > 250 || !validDigest(decision.Fingerprint) || len(decision.Note) > 4000 {
			return fmt.Errorf("invalid decision %q", id)
		}
	}
	return nil
}

func (r Revision) validate() error {
	if len(r.BOM) > maxItems || len(r.Steps) > maxItems || len(r.Occurrences) > maxItems || len(r.Assets) > 500 || len(r.SourceCSV) > MaxAssetBytes {
		return errors.New("revision exceeds item or source limits")
	}
	parts := map[string]bool{}
	for i, part := range r.BOM {
		if err := validatePart(part); err != nil {
			return fmt.Errorf("bom row %d: %w", i+2, err)
		}
		if parts[part.SKU] {
			return fmt.Errorf("bom row %d: duplicate sku %q", i+2, part.SKU)
		}
		parts[part.SKU] = true
	}
	steps := map[string]bool{}
	for _, step := range r.Steps {
		if !SafeID(step.ID) || steps[step.ID] || step.Quantity < 0 || step.Quantity > maxQuantity || len(step.Occurrences) > maxItems || len(step.After) > maxItems {
			return fmt.Errorf("invalid or duplicate step %q", step.ID)
		}
		steps[step.ID] = true
	}
	occurrences := map[string]bool{}
	for _, occurrence := range r.Occurrences {
		if !SafeID(occurrence.ID) || occurrences[occurrence.ID] {
			return fmt.Errorf("invalid or duplicate occurrence %q", occurrence.ID)
		}
		occurrences[occurrence.ID] = true
	}
	assets := map[string]bool{}
	for _, asset := range r.Assets {
		if !SafeID(asset.ID) || assets[asset.ID] || strings.TrimSpace(asset.Name) == "" {
			return fmt.Errorf("invalid or duplicate asset %q", asset.ID)
		}
		if len(asset.Data) > MaxAssetBytes || (asset.SHA256 != "" && hash(asset.Data) != asset.SHA256) {
			return fmt.Errorf("asset %q exceeds size limit or has the wrong SHA-256", asset.ID)
		}
		if len(asset.Data) != 0 && !assetTypeMatches(asset) {
			return fmt.Errorf("asset %q does not match type of %q", asset.ID, asset.Name)
		}
		if asset.View != nil && !asset.View.valid() {
			return fmt.Errorf("asset %q has an invalid camera view", asset.ID)
		}

		assets[asset.ID] = true
	}
	return nil
}

func assetTypeMatches(asset Asset) bool {
	switch strings.ToLower(path.Ext(asset.Name)) {
	case ".png":
		return bytes.HasPrefix(asset.Data, []byte{137, 'P', 'N', 'G', 13, 10, 26, 10})
	case ".jpg", ".jpeg":
		return bytes.HasPrefix(asset.Data, []byte{255, 216, 255})
	case ".webp":
		return len(asset.Data) >= 12 && string(asset.Data[:4]) == "RIFF" && string(asset.Data[8:12]) == "WEBP"
	case ".gif":
		return bytes.HasPrefix(asset.Data, []byte("GIF87a")) || bytes.HasPrefix(asset.Data, []byte("GIF89a"))
	case ".glb":
		return len(asset.Data) >= 12 && string(asset.Data[:4]) == "glTF" && binary.LittleEndian.Uint32(asset.Data[4:8]) == 2 && int(binary.LittleEndian.Uint32(asset.Data[8:12])) == len(asset.Data)
	default:
		return true
	}
}

func validatePart(part Part) error {
	if part.SKU == "" || part.SKU != strings.TrimSpace(part.SKU) || len(part.SKU) > 200 || strings.ContainsAny(part.SKU, "\r\n\x00") {
		return errors.New("sku is empty or invalid")
	}
	if strings.TrimSpace(part.Name) == "" {
		return errors.New("name is empty")
	}
	if part.Quantity < 0 || part.Quantity > maxQuantity {
		return errors.New("quantity is outside the allowed range")
	}
	for _, number := range []*int{part.Install, part.Spare} {
		if number != nil && (*number < 0 || *number > maxQuantity) {
			return errors.New("install/spare is outside the allowed range")
		}
	}
	return nil
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fingerprint(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return hash(data)
}

func validDigest(value string) bool {
	digest, err := hex.DecodeString(value)
	return err == nil && len(digest) == sha256.Size && strings.ToLower(value) == value
}

func Decode(data []byte, value any) error {
	return decodeSized(data, value, MaxInputBytes)
}

func decodeSized(data []byte, value any, limit int) error {
	if len(data) > limit {
		return errors.New("input exceeds 32 MiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("expected exactly one JSON value")
	}
	return nil
}
