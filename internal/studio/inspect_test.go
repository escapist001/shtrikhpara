package studio

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestInspectBundleListsVerifiedFilesInOrder(t *testing.T) {
	_, bundle, err := BuildPackage(readyInput())
	if err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		t.Fatal(err)
	}
	// Архиватор может менять порядок записей. Список для просмотра
	// должен остаться таким же, как у исходного выпуска.
	var reversed bytes.Buffer
	writer := zip.NewWriter(&reversed)
	for i := len(reader.File) - 1; i >= 0; i-- {
		if err := writer.Copy(reader.File[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	original := bytes.Clone(reversed.Bytes())
	result := InspectBundle(reversed.Bytes())
	if !result.Validation.Valid || len(result.Files) == 0 {
		t.Fatalf("inspection = %#v", result)
	}
	var total, compressed uint64
	seen := map[string]bool{}
	if len(result.Files) != len(reader.File) {
		t.Fatal("incomplete ZIP inventory")
	}
	for i, entry := range result.Files {
		if i > 0 && result.Files[i-1].Path >= entry.Path {
			t.Fatal("files are not sorted")
		}
		seen[entry.Path] = true
		source := reader.File[i]
		if source.Name != entry.Path || source.UncompressedSize64 != entry.Bytes || source.CompressedSize64 != entry.CompressedBytes {
			t.Fatalf("entry metadata mismatch: %#v", entry)
		}
		total += entry.Bytes
		compressed += entry.CompressedBytes
	}
	if !seen["manifest.json"] || !seen["instruction.html"] || total != result.TotalBytes || compressed != result.CompressedBytes {
		t.Fatalf("incomplete inventory: %#v", result)
	}
	if !bytes.Equal(reversed.Bytes(), original) {
		t.Fatal("input changed")
	}
}

func TestInspectBundleDoesNotListInvalidContents(t *testing.T) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	entry, _ := writer.Create("unexpected.txt")
	_, _ = entry.Write([]byte("example"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{[]byte("not a ZIP"), buffer.Bytes()} {
		result := InspectBundle(data)
		if result.Validation.Valid || len(result.Validation.Errors) == 0 || result.Files == nil ||
			len(result.Files) != 0 || result.TotalBytes != 0 || result.CompressedBytes != 0 {
			t.Fatalf("invalid archive was listed: %#v", result)
		}
	}
}

func TestInspectBundleExecuteMatchesDirectCall(t *testing.T) {
	_, bundle, err := BuildPackage(readyInput())
	if err != nil {
		t.Fatal(err)
	}
	input, _ := json.Marshal(struct {
		Data []byte `json:"data"`
	}{bundle})
	output, err := Execute("inspect-bundle", input)
	if err != nil {
		t.Fatal(err)
	}
	var result BundleInspection
	if err := json.Unmarshal(output, &result); err != nil || !reflect.DeepEqual(result, InspectBundle(bundle)) {
		t.Fatalf("result = %s, error = %v", output, err)
	}
	if bytes.Contains(output, []byte(`"snapshot":`)) {
		t.Fatal("inspection should not include a project snapshot")
	}
	verification, err := Execute("verify-bundle", input)
	if err != nil {
		t.Fatal(err)
	}
	var report BundleVerification
	if err := json.Unmarshal(verification, &report); err != nil || report.Snapshot == nil ||
		report.Snapshot.Project.ID != "board" || !reflect.DeepEqual(report.BundleInspection, result) {
		t.Fatalf("verification lost snapshot or file list: %#v, %v", report, err)
	}
	if _, err := Execute("inspect-bundle", []byte(`{"data":"AA==","extra":1}`)); err == nil {
		t.Fatalf("invalid envelope accepted: %v", err)
	}
}
