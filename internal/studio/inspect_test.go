package studio

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"testing"
)

func TestInspectBundleListsVerifiedFilesInOrder(t *testing.T) {
	_, bundle, err := BuildPackage(readyInput())
	if err != nil {
		t.Fatal(err)
	}
	original := append([]byte(nil), bundle...)
	result := InspectBundle(bundle)
	if !result.Validation.Valid || len(result.Files) == 0 {
		t.Fatalf("inspection = %#v", result)
	}
	var total, compressed uint64
	seen := map[string]bool{}
	for i, entry := range result.Files {
		if i > 0 && result.Files[i-1].Path >= entry.Path {
			t.Fatal("files are not sorted")
		}
		seen[entry.Path] = true
		total += entry.Bytes
		compressed += entry.CompressedBytes
	}
	if !seen["manifest.json"] || !seen["instruction.html"] || total != result.TotalBytes || compressed != result.CompressedBytes {
		t.Fatalf("incomplete inventory: %#v", result)
	}
	if !bytes.Equal(bundle, original) {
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
		if result.Validation.Valid || len(result.Files) != 0 || result.TotalBytes != 0 {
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
	if err := json.Unmarshal(output, &result); err != nil || !result.Validation.Valid || len(result.Files) == 0 {
		t.Fatalf("result = %s, error = %v", output, err)
	}
	if _, err := Execute("inspect-bundle", []byte(`{"data":"AA==","extra":1}`)); err == nil {
		t.Fatalf("invalid envelope accepted: %v", err)
	}
}
