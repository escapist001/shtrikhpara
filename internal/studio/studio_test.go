package studio

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func fixtures() CompareInput {
	return CompareInput{Project: Project{ID: "board", Title: "Board", Decisions: map[string]Decision{}, Revisions: []Revision{
		{ID: "R4", BOM: []Part{{SKU: "C1", Name: "Cassette", Quantity: 13}}, Steps: []Step{{ID: "load", SKU: "C1", Quantity: 13, Asset: "photo"}}, Assets: []Asset{{ID: "photo", Name: "Photo", Data: []byte("before")}}},
		{ID: "R5", BOM: []Part{{SKU: "C1", Name: "Cassette", Quantity: 14, Install: number(1), Spare: number(13)}, {SKU: "N1", Name: "Nut", Quantity: 1}}, Steps: []Step{{ID: "load", SKU: "C1", Quantity: 14, Occurrences: []string{"cassette"}, Asset: "photo"}}, Occurrences: []Occurrence{{ID: "cassette", SKU: "C1"}}, Assets: []Asset{{ID: "photo", Name: "Photo", Data: []byte("after")}}},
	}}, From: "R4", To: "R5"}
}

func number(n int) *int { return &n }

func findIssue(t *testing.T, report Report, kind string) Issue {
	t.Helper()
	for _, issue := range report.Issues {
		if issue.Kind == kind {
			return issue
		}
	}
	t.Fatalf("issue %q absent in %#v", kind, report.Issues)
	return Issue{}
}

func TestIndependentChecksAndReopening(t *testing.T) {
	input := fixtures()
	report, err := Compare(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Changes) != 2 || report.Changes[0].After != 14 || report.Changes[1].Kind != "added" {
		t.Fatalf("changes = %#v", report.Changes)
	}
	manual := findIssue(t, report, "manual-count")
	if manual.CanDecide || findIssue(t, report, "unbound-sku").CanDecide {
		t.Fatal("structural issues can be acknowledged")
	}
	photo := findIssue(t, report, "asset-changed")
	if !photo.CanDecide || photo.Resolved {
		t.Fatal("the new photo has to be reviewed")
	}
	input.Project.Decisions[photo.ID] = Decision{Fingerprint: photo.Fingerprint, Note: "Same mounting position"}
	draft := &input.Project.Revisions[1]
	draft.Steps[0].Quantity = 1
	draft.Steps = append(draft.Steps, Step{ID: "nut", SKU: "N1", Quantity: 1, Occurrences: []string{"nut"}})
	draft.Occurrences = append(draft.Occurrences, Occurrence{ID: "nut", SKU: "N1"})
	report, err = Compare(input)
	if err != nil || len(report.Issues) != 1 || !report.Issues[0].Resolved {
		t.Fatalf("fixed comparison = %#v, %v", report, err)
	}
	draft.Assets[0].Data = []byte("new frame")
	report, err = Compare(input)
	if err != nil || len(report.Issues) != 1 || report.Issues[0].Resolved || report.Issues[0].Fingerprint == photo.Fingerprint {
		t.Fatalf("photo retry = %#v, %v", report, err)
	}
}

func TestRulesCheckWrongOrderConfigurationAndPhysicalCoverage(t *testing.T) {
	input := fixtures()
	draft := &input.Project.Revisions[1]
	draft.BOM[0].Install = number(2)
	draft.BOM[0].Spare = number(11)
	draft.Steps[0].Configuration = "left"
	draft.Steps[0].After = []string{"nut"}
	draft.Assets[0].Configuration = "right"
	draft.Steps = append(draft.Steps, Step{ID: "nut", SKU: "N1", Quantity: 1, Occurrences: []string{"nut"}})
	draft.Occurrences = append(draft.Occurrences, Occurrence{ID: "nut", SKU: "N1"})
	report, err := Compare(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"allocation", "occurrence-count", "step-order", "asset-configuration"} {
		if findIssue(t, report, kind).CanDecide {
			t.Errorf("%s unexpectedly permits acknowledgement", kind)
		}
	}
}

func TestCSVColumnsAndRowErrors(t *testing.T) {
	parts, err := ParseCSV(CSVInput{Text: "\ufeffназвание;артикул;количество\nКассета;CAS;14\n"})
	if err != nil || len(parts) != 1 || parts[0].SKU != "CAS" || parts[0].Quantity != 14 {
		t.Fatalf("parts = %#v, %v", parts, err)
	}
	parts, err = ParseCSV(CSVInput{Text: "stock,caption,pieces\nx,Test,3", Columns: CSVColumns{SKU: "stock", Name: "caption", Quantity: "pieces"}})
	if err != nil || len(parts) != 1 || parts[0].Name != "Test" {
		t.Fatalf("mapped parts = %#v, %v", parts, err)
	}
	_, err = ParseCSV(CSVInput{Text: "sku,name,quantity\nA,Washer,1\nB,Nut,no"})
	if err == nil || !strings.Contains(err.Error(), "3") || !strings.Contains(err.Error(), "quantity") {
		t.Fatalf("invalid quantity = %v", err)
	}
}

func readyInput() CompareInput {
	input := fixtures()
	draft := &input.Project.Revisions[1]
	draft.BOM = draft.BOM[:1]
	draft.Steps[0].Quantity = 1
	draft.Assets[0].Data = []byte("before")
	input.Project.Revisions[0].Steps[0].Occurrences = []string{"cassette"}
	return input
}

func TestPackageIsReproducibleAndDetectsChangedInstructions(t *testing.T) {
	input := readyInput()
	manifest, bundle, err := BuildPackage(input)
	if err != nil {
		t.Fatal(err)
	}
	nextManifest, nextBundle, err := BuildPackage(input)
	if err != nil || !bytes.Equal(manifest, nextManifest) || !bytes.Equal(bundle, nextBundle) {
		t.Fatal("release changed without any input changes")
	}
	snapshot, check := VerifyBundle(bundle)
	if !check.Valid || snapshot.Project.ID != "board" || !VerifyManifest(manifest).Valid {
		t.Fatalf("valid bundle rejected: %#v", check)
	}
	var tampered bytes.Buffer
	writer := zip.NewWriter(&tampered)
	reader, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range reader.File {
		data, err := reader.Open(entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		target, err := writer.Create(entry.Name)
		if err == nil && entry.Name == "instruction.html" {
			_, err = io.WriteString(target, "tampered")
		} else if err == nil {
			_, err = io.Copy(target, data)
		}
		data.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	_, check = VerifyBundle(tampered.Bytes())
	if check.Valid || !strings.Contains(strings.Join(check.Errors, " "), "instruction.html") {
		t.Fatalf("changed instruction accepted: %#v", check)
	}
	if report := BundleReport(tampered.Bytes()); report.Snapshot != nil || report.Validation.Valid ||
		len(report.Files) != 0 || report.TotalBytes != 0 || report.CompressedBytes != 0 {
		t.Fatal("tampered instructions exposed an unverified snapshot or inventory")
	}
	var document map[string]any
	if err := json.Unmarshal(manifest, &document); err != nil {
		t.Fatal(err)
	}
	document["project"] = "elsewhere"
	badManifest, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if VerifyManifest(badManifest).Valid {
		t.Fatal("changed manifest accepted")
	}
}
func TestFullCoverageReportsThreeIndependentChecks(t *testing.T) {
	input := readyInput()
	draft := &input.Project.Revisions[1]
	draft.BOM[0] = Part{SKU: "C1", Name: "Cassette", Quantity: 14, Install: number(14), Spare: number(0)}
	draft.Steps[0].Quantity = 14
	draft.Steps[0].Occurrences = []string{"cassette"}
	draft.Occurrences = append(draft.Occurrences, Occurrence{ID: "last", SKU: "C1"})
	draft.Steps[0].Asset = ""
	input.Project.Revisions[0].Steps[0].Asset = ""
	assertKinds := func(want ...string) {
		t.Helper()
		report, err := Compare(input)
		if err != nil {
			t.Fatal(err)
		}
		var kinds []string
		for _, issue := range report.Issues {
			kinds = append(kinds, issue.Kind)
		}
		if strings.Join(kinds, ",") != strings.Join(want, ",") {
			t.Fatalf("issue kinds = %v, want %v", kinds, want)
		}
	}
	assertKinds("manual-count", "occurrence-count", "unbound-sku")
	draft.BOM[0].Install, draft.BOM[0].Spare = number(2), number(12)
	assertKinds("manual-count", "unbound-sku")
	draft.Steps[0].Quantity = 2
	assertKinds("unbound-sku")
	draft.Steps[0].Occurrences = append(draft.Steps[0].Occurrences, "last")
	assertKinds()
}

func TestBundleAcceptsCanonicalManifest(t *testing.T) {
	manifest, err := BuildManifest(readyInput())
	if err != nil {
		t.Fatal(err)
	}
	output, err := Execute("bundle", manifest)
	if err != nil {
		t.Fatal(err)
	}
	var bundle struct{ Data []byte }
	if err := json.Unmarshal(output, &bundle); err != nil {
		t.Fatal(err)
	}
	_, verification := VerifyBundle(bundle.Data)
	if !verification.Valid {
		t.Fatalf("manifest bundle is invalid: %v", verification.Errors)
	}
}
func TestSavedViewChangesTheEvidenceFingerprint(t *testing.T) {
	input := fixtures()
	draft := &input.Project.Revisions[1]
	draft.Steps[0].Quantity = 1
	draft.Steps = append(draft.Steps, Step{ID: "nut", SKU: "N1", Quantity: 1, Occurrences: []string{"nut"}})
	draft.Occurrences = append(draft.Occurrences, Occurrence{ID: "nut", SKU: "N1"})
	initial := CameraView{Position: Vector3{1, 2, 3}, Target: Vector3{0, 0, 0}, Revision: "R5", Pose: 0.5}
	draft.Assets[0].View = &initial
	report, err := Compare(input)
	if err != nil {
		t.Fatal(err)
	}
	evidence := findIssue(t, report, "asset-changed")
	input.Project.Decisions[evidence.ID] = Decision{Fingerprint: evidence.Fingerprint, Note: "Approved view"}
	manifest, err := BuildManifest(input)
	if err != nil || !VerifyManifest(manifest).Valid {
		t.Fatalf("camera view was not preserved: %v", err)
	}
	draft.Assets[0].View.Pose = 0.7
	report, err = Compare(input)
	if err != nil {
		t.Fatal(err)
	}
	evidence = findIssue(t, report, "asset-changed")
	if evidence.Resolved || !evidence.Reopened {
		t.Fatalf("an edited camera view did not reopen evidence: %#v", evidence)
	}
}
