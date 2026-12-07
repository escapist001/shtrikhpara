package revision

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func sample() (fstest.MapFS, Decision, Decision) {
	old := []byte("old photo")
	new := []byte("new photo")
	hash := fmt.Sprintf("%x", sha256.Sum256(new))
	files := fstest.MapFS{
		"before.csv":        {Data: []byte("part_id,qty\nST-20,4\nCTRL-01,1\n")},
		"after.csv":         {Data: []byte("part_id,qty\nST-25,4\nCTRL-01,1\n")},
		"media/before.webp": {Data: old},
		"media/after.webp":  {Data: new},
		"project.json": {Data: []byte(fmt.Sprintf(`{
		  "title":"Световой стол","before":"R3","after":"R4",
		  "replacements":[{"from":"ST-20","to":"ST-25"}],
		  "references":[
		    {"id":"step-04","page":6,"kind":"step","label":"Шаг 04","part":"ST-20"},
		    {"id":"photo-04b","page":6,"kind":"photo","label":"Фото 04-Б","part":"ST-20","photo":{
		      "before":"media/before.webp","after":"media/after.webp","sha256":"%s"
		    }},
		    {"id":"step-05","page":7,"kind":"step","label":"Шаг 05","part":"CTRL-01"}
		  ]
		}`, hash))},
	}
	return files, Decision{Reference: "step-04", Part: "ST-25"},
		Decision{Reference: "photo-04b", Part: "ST-25", Photo: "media/after.webp", SHA256: hash}
}

func TestReviewProgressAndCanonicalExport(t *testing.T) {
	files, step, photo := sample()
	cases := []struct {
		name      string
		decisions []Decision
		open      int
	}{
		{"initial", nil, 2},
		{"step first", []Decision{step}, 1},
		{"photo first", []Decision{photo}, 1},
		{"complete", []Decision{step, photo}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := Evaluate(files.ReadFile, tc.decisions)
			if err != nil {
				t.Fatal(err)
			}
			if report.Open != tc.open || len(report.Checks) != 3 {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.Checks[2].State != "unchanged" {
				t.Fatalf("unchanged reference altered: %+v", report.Checks[2])
			}
		})
	}
	first, err := Render(files.ReadFile, []Decision{step, photo})
	if err != nil {
		t.Fatal(err)
	}
	reversed, err := Render(files.ReadFile, []Decision{photo, step})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, reversed) || !bytes.HasSuffix(first, []byte("\n")) {
		t.Fatal("export must be canonical, including its final newline")
	}
}

func TestPhotoFailureKeepsReviewOpen(t *testing.T) {
	files, step, photo := sample()
	files["media/after.webp"] = &fstest.MapFile{Data: []byte("tampered")}
	report, err := Evaluate(files.ReadFile, []Decision{step, photo})
	if err != nil {
		t.Fatal(err)
	}
	if report.Open != 1 || report.Checks[0].Reason != "photo_hash_mismatch" {
		t.Fatalf("tampered photo was not rejected: %+v", report)
	}
}

func TestDecisionsMustMatchTheDeclaredPartAndPhoto(t *testing.T) {
	files, step, photo := sample()
	step.Part = "CTRL-01"
	photo.Photo = "media/before.webp"
	report, err := Evaluate(files.ReadFile, []Decision{step, photo})
	if err != nil {
		t.Fatal(err)
	}
	if report.Open != 2 || report.Checks[0].Reason != "photo_not_confirmed" || report.Checks[1].Reason != "wrong_replacement" {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestInvalidInputDoesNotProduceAManifest(t *testing.T) {
	t.Run("duplicate part", func(t *testing.T) {
		files, _, _ := sample()
		files["after.csv"] = &fstest.MapFile{Data: []byte("part_id,qty\nST-25,4\nST-25,2\n")}
		if _, err := Render(files.ReadFile, nil); err == nil || !strings.Contains(err.Error(), "ST-25") {
			t.Fatalf("expected duplicate part error, got %v", err)
		}
	})
	t.Run("unknown decision", func(t *testing.T) {
		files, _, _ := sample()
		if _, err := Render(files.ReadFile, []Decision{{Reference: "missing", Part: "ST-25"}}); err == nil {
			t.Fatal("unknown reference must be rejected")
		}
	})
	t.Run("duplicate decisions", func(t *testing.T) {
		files, step, _ := sample()
		if _, err := Render(files.ReadFile, []Decision{step, step}); err == nil {
			t.Fatal("ambiguous decisions must be rejected")
		}
	})
}

func TestHashCaseDoesNotChangeTheReviewedPhoto(t *testing.T) {
	files, step, photo := sample()
	photo.SHA256 = strings.ToUpper(photo.SHA256)
	metadata := files["project.json"]
	metadata.Data = []byte(strings.ReplaceAll(string(metadata.Data), strings.ToLower(photo.SHA256), photo.SHA256))
	report, err := Evaluate(files.ReadFile, []Decision{step, photo})
	if err != nil {
		t.Fatal(err)
	}
	if report.Open != 0 || report.Checks[0].PhotoSHA256 != strings.ToLower(photo.SHA256) {
		t.Fatalf("same digest should resolve and export canonically: %+v", report)
	}
}

func quantitySample() (fstest.MapFS, Decision, Decision) {
	files, step, photo := sample()
	files["before.csv"].Data = []byte("part_id,qty\nST-20,4\nSCR-M3,3\nCTRL-01,1\n")
	files["after.csv"].Data = []byte("part_id,qty\nST-25,4\nCTRL-01,1\nSCR-M3,5\n")
	metadata := files["project.json"]
	metadata.Data = bytes.Replace(metadata.Data, []byte(`"references":[`), []byte(`"references":[
	  {"id":"qty-06","page":8,"kind":"quantity","label":"Крепёж · шаг 06","part":"SCR-M3"},`), 1)
	return files, step, photo
}

func TestQuantityReviewUsesBOMCountsAndConfirmsTheTarget(t *testing.T) {
	files, step, photo := quantitySample()
	for _, tc := range []struct {
		name, decision, state, reason string
		open, currentQty              int
	}{
		{"initial", `[]`, "open", "review_required", 1, 3},
		{"wrong count", `[{"reference":"qty-06","part":"SCR-M3","qty":4}]`, "open", "wrong_quantity", 1, 3},
		{"missing count", `[{"reference":"qty-06","part":"SCR-M3"}]`, "open", "wrong_quantity", 1, 3},
		{"wrong part", `[{"reference":"qty-06","part":"CTRL-01","qty":5}]`, "open", "wrong_quantity", 1, 3},
		{"confirmed", `[{"reference":"qty-06","part":"SCR-M3","qty":5}]`, "resolved", "", 0, 5},
		{"undone", `[]`, "open", "review_required", 1, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quantity, err := DecodeDecisions([]byte(tc.decision))
			if err != nil {
				t.Fatal(err)
			}
			data, err := Render(files.ReadFile, append([]Decision{step, photo}, quantity...))
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				Open   int
				Checks []struct {
					ID, Kind, State, Reason, TargetPart string
					PreviousQty, CurrentQty, TargetQty  int
				}
			}
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err)
			}
			if report.Open != tc.open || len(report.Checks) != 4 {
				t.Fatalf("unexpected review count: %+v", report)
			}
			check := report.Checks[1]
			if check.ID != "qty-06" || check.Kind != "quantity" || check.TargetPart != "SCR-M3" ||
				check.PreviousQty != 3 || check.CurrentQty != tc.currentQty || check.TargetQty != 5 ||
				check.State != tc.state || check.Reason != tc.reason {
				t.Fatalf("unexpected quantity check: %+v", check)
			}
			if tc.open == 0 {
				reordered, err := Render(files.ReadFile, append(quantity, photo, step))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(data, reordered) {
					t.Fatal("decision order changed the exported report")
				}
			}
		})
	}
}

func TestBOMReportIncludesTheSortedUnionOfParts(t *testing.T) {
	files, _, _ := quantitySample()
	withoutQuantityReference, _, _ := sample()
	files["project.json"] = withoutQuantityReference["project.json"]
	data, err := Render(files.ReadFile, nil)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		Part   string `json:"part"`
		Before int    `json:"beforeQty"`
		After  int    `json:"afterQty"`
		State  string `json:"state"`
	}
	var report struct {
		BOM []row `json:"bom"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	want := []row{
		{"CTRL-01", 1, 1, "unchanged"},
		{"SCR-M3", 3, 5, "quantity"},
		{"ST-20", 4, 0, "removed"},
		{"ST-25", 0, 4, "added"},
	}
	if !slices.Equal(report.BOM, want) {
		t.Fatalf("BOM = %+v, want %+v", report.BOM, want)
	}
}

func TestQuantityReferenceRequiresADifferentCountForAnExistingPart(t *testing.T) {
	for _, after := range []string{
		"part_id,qty\nST-25,4\nCTRL-01,1\nSCR-M3,3\n",
		"part_id,qty\nST-25,4\nCTRL-01,1\n",
	} {
		files, _, _ := quantitySample()
		files["after.csv"].Data = []byte(after)
		if _, err := Render(files.ReadFile, nil); err == nil || !strings.Contains(err.Error(), "invalid quantity reference") {
			t.Fatalf("expected an invalid quantity reference, got %v", err)
		}
	}
}
