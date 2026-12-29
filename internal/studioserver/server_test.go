package studioserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/escapist001/shtrikhpara/internal/studio"
)

func testProject() studio.Project {
	return studio.Project{ID: "test", Title: "Test assembly", Revisions: []studio.Revision{
		{ID: "R4", BOM: []studio.Part{{SKU: "A", Name: "Bracket", Quantity: 1}}, Steps: []studio.Step{{ID: "attach", Title: "Attach", SKU: "A", Quantity: 1}}},
		{ID: "R5", BOM: []studio.Part{{SKU: "A", Name: "Bracket", Quantity: 2}}, Steps: []studio.Step{{ID: "attach", Title: "Attach", SKU: "A", Quantity: 2}}},
	}}
}

func request(handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	out := httptest.NewRecorder()
	handler.ServeHTTP(out, httptest.NewRequest(method, path, bytes.NewReader(payload)))
	return out
}

func decodeTest[T any](t *testing.T, response *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var result T
	if response.Code != status || json.Unmarshal(response.Body.Bytes(), &result) != nil {
		t.Fatalf("response = %d %s (expected %d)", response.Code, response.Body, status)
	}
	return result
}

func testStore(t *testing.T, run func(*testing.T, *Store)) {
	t.Helper()
	t.Run("disk", func(t *testing.T) {
		store, err := OpenDisk(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		run(t, store)
	})
	if connection := os.Getenv("STUDIO_TEST_DATABASE_URL"); connection != "" {
		t.Run("postgres", func(t *testing.T) {
			store, err := OpenPostgres(t.Context(), connection)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(store.Close)
			run(t, store)
		})
	}
}

func TestConcurrentWritesOneWinner(t *testing.T) {
	testStore(t, func(t *testing.T, store *Store) {
		handler := NewHandler(store, "")
		project := testProject()
		project.ID = "concurrent-" + digest([]byte(t.TempDir()))[:16]
		path := "/api/studio/projects/" + project.ID
		project = decodeTest[studio.Project](t, request(handler, "PUT", path, project), 200)
		if project.Version != 1 {
			t.Fatalf("created version = %d", project.Version)
		}
		results := make(chan int, 8)
		var group sync.WaitGroup
		for i := range cap(results) {
			group.Add(1)
			go func() {
				defer group.Done()
				edit := project
				edit.Title = fmt.Sprint("Client ", i)
				results <- request(handler, "PUT", path, edit).Code
			}()
		}
		group.Wait()
		close(results)
		success, conflicts := 0, 0
		for status := range results {
			switch status {
			case 200:
				success++
			case 409:
				conflicts++
			default:
				t.Errorf("unexpected status %d", status)
			}
		}
		if success != 1 || conflicts != 7 {
			t.Fatalf("success=%d, conflicts=%d", success, conflicts)
		}
	})
}

func TestBundleInventoryEndpoints(t *testing.T) {
	handler := NewHandler(nil, "")
	_, data, err := studio.BuildPackage(studio.CompareInput{Project: testProject(), From: "R4", To: "R5"})
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"inspect-bundle", "verify-bundle"} {
		post := func(archive []byte) studio.BundleVerification {
			t.Helper()
			response := request(handler, "POST", "/api/studio/"+operation, ImportInput{Data: archive})
			return decodeTest[studio.BundleVerification](t, response, http.StatusOK)
		}
		valid := post(data)
		if !valid.Validation.Valid || len(valid.Files) == 0 || valid.TotalBytes == 0 || valid.CompressedBytes == 0 ||
			(valid.Snapshot != nil) != (operation == "verify-bundle") {
			t.Fatalf("%s: wrong inventory or snapshot: %#v", operation, valid)
		}
		invalid := post(data[:len(data)/2])
		if invalid.Validation.Valid || len(invalid.Validation.Errors) == 0 || invalid.Snapshot != nil ||
			invalid.Files == nil || len(invalid.Files) != 0 || invalid.TotalBytes != 0 || invalid.CompressedBytes != 0 {
			t.Fatalf("%s: truncated ZIP returned data: %#v", operation, invalid)
		}
	}
}

func TestReleaseRetriesAndStaysImmutableAfterRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(store, "")
	path := "/api/studio/projects/test"
	project := decodeTest[studio.Project](t, request(handler, "PUT", path, testProject()), 200)
	input := ReleaseInput{From: "R4", To: "R5", Version: project.Version, IdempotencyKey: "once"}
	release := decodeTest[Release](t, request(handler, "POST", path+"/releases", input), 200)
	if release.Revision != "R5" || !studio.VerifyManifest(release.Manifest).Valid {
		t.Fatalf("release invalid: %#v", release)
	}
	store.Close()
	reopened, err := OpenDisk(dir)
	if err != nil {
		t.Fatal(err)
	}
	handler = NewHandler(reopened, "")
	again := decodeTest[Release](t, request(handler, "POST", path+"/releases", input), 200)
	if again.ID != release.ID || !bytes.Equal(again.Manifest, release.Manifest) {
		t.Fatal("retry changed release")
	}
	input.From = "R5"
	decodeTest[map[string]any](t, request(handler, "POST", path+"/releases", input), 409)
	project = decodeTest[studio.Project](t, request(handler, "GET", path, nil), 200)
	project.Revisions[0].Steps[0].Title = "changed after release"
	decodeTest[map[string]any](t, request(handler, "PUT", path, project), 409)
	bundle := request(handler, "GET", path+"/releases/"+release.ID+"/bundle", nil)
	if _, check := studio.VerifyBundle(bundle.Body.Bytes()); bundle.Code != 200 || !check.Valid {
		t.Fatalf("reopened bundle invalid: %d %#v", bundle.Code, check)
	}
	restored := decodeTest[studio.Project](t, request(handler, "POST", path+"/releases/"+release.ID+"/restore", RestoreInput{Version: project.Version, Revision: "R6"}), 200)
	if restored.Version != 3 || restored.Revisions[2].ID != "R6" || restored.Revisions[2].Steps[0].Title != "Attach" || len(restored.Releases) != 1 {
		t.Fatalf("restore = %#v", restored)
	}
}

func TestBlockedReleaseDoesNotMutateDraftAndSuccessfulRequestCanRace(t *testing.T) {
	testStore(t, func(t *testing.T, store *Store) {
		handler := NewHandler(store, "")
		project := testProject()
		project.ID = "release-" + digest([]byte(t.TempDir()))[:16]
		path := "/api/studio/projects/" + project.ID
		project.Revisions[1].Steps[0].Quantity = 1
		project = decodeTest[studio.Project](t, request(handler, "PUT", path, project), 200)
		input := ReleaseInput{From: "R4", To: "R5", Version: project.Version, IdempotencyKey: "once"}
		decodeTest[map[string]any](t, request(handler, "POST", path+"/releases", input), 422)
		refreshed := decodeTest[studio.Project](t, request(handler, "GET", path, nil), 200)
		if len(refreshed.Releases) != 0 || refreshed.Version != project.Version {
			t.Fatalf("failed release mutated draft: %#v", refreshed)
		}
		project.Revisions[1].Steps[0].Quantity = 2
		project = decodeTest[studio.Project](t, request(handler, "PUT", path, project), 200)
		input.Version = project.Version
		replies := make(chan *httptest.ResponseRecorder, 4)
		var group sync.WaitGroup
		for range cap(replies) {
			group.Add(1)
			go func() {
				defer group.Done()
				replies <- request(handler, "POST", path+"/releases", input)
			}()
		}
		group.Wait()
		close(replies)
		var id string
		for reply := range replies {
			result := decodeTest[Release](t, reply, 200)
			if id == "" {
				id = result.ID
			} else if result.ID != id {
				t.Fatal("duplicate request produced two releases")
			}
		}
		refreshed = decodeTest[studio.Project](t, request(handler, "GET", path, nil), 200)
		if refreshed.Version != project.Version+1 || len(refreshed.Releases) != 1 {
			t.Fatalf("unexpected final project: %#v", refreshed)
		}
		history := decodeTest[[]AuditEvent](t, request(handler, "GET", path+"/history", nil), 200)
		if len(history) != 3 || history[2].Release != id {
			t.Fatalf("audit history = %#v", history)
		}
	})
}
func TestVerifiedPackageCanRestoreAStandaloneProject(t *testing.T) {
	store, err := OpenDisk(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(store, "")
	source := testProject()
	source.Revisions[1].SourceCSV = "sku,name,quantity\nA,Bracket,2\n"
	_, archive, err := studio.BuildPackage(studio.CompareInput{Project: source, From: "R4", To: "R5"})
	if err != nil {
		t.Fatal(err)
	}
	input := ImportInput{Data: archive, ID: "restored"}
	project := decodeTest[studio.Project](t, request(handler, "POST", "/api/studio/projects/import", input), 200)
	if project.ID != "restored" || len(project.Revisions) != 2 || project.Revisions[1].SourceCSV != source.Revisions[1].SourceCSV {
		t.Fatalf("imported project = %#v", project)
	}
	project = decodeTest[studio.Project](t, request(handler, "GET", "/api/studio/projects/restored", nil), 200)
	if project.Revisions[1].SourceCSV != source.Revisions[1].SourceCSV {
		t.Fatal("original CSV was not preserved by storage")
	}
	input.ID = "damaged"
	input.Data = []byte("invalid zip")
	decodeTest[map[string]any](t, request(handler, "POST", "/api/studio/projects/import", input), 422)
	decodeTest[map[string]any](t, request(handler, "GET", "/api/studio/projects/damaged", nil), 404)
}
