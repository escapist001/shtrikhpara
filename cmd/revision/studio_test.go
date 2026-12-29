package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/escapist001/shtrikhpara/internal/studio"
)

func TestBundleCommandsAcceptZIPAndJSON(t *testing.T) {
	revision := func(id string) studio.Revision {
		return studio.Revision{
			ID:    id,
			BOM:   []studio.Part{{SKU: "A", Name: "Bracket", Quantity: 1}},
			Steps: []studio.Step{{ID: "attach", Title: "Attach", SKU: "A", Quantity: 1}},
		}
	}
	project := studio.Project{ID: "demo", Title: "Demo", Revisions: []studio.Revision{revision("R1"), revision("R2")}}
	_, zip, err := studio.BuildPackage(studio.CompareInput{Project: project, From: "R1", To: "R2"})
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := json.Marshal(map[string][]byte{"data": zip})
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"inspect-bundle", "verify-bundle"} {
		raw, err := studioResult(operation, zip)
		if err != nil {
			t.Fatal(err)
		}
		wrapped, err := studioResult(operation, envelope)
		if err != nil || !bytes.Equal(raw, wrapped) {
			t.Fatalf("%s: ZIP and JSON results differ: %v", operation, err)
		}
		var verified studio.BundleVerification
		if err := json.Unmarshal(raw, &verified); err != nil || !verified.Validation.Valid || len(verified.Files) == 0 {
			t.Fatalf("%s: invalid inventory: %v", operation, err)
		}
		broken, err := studioResult(operation, []byte("damaged ZIP"))
		if err != nil {
			t.Fatal(err)
		}
		var invalid studio.BundleVerification
		if err := json.Unmarshal(broken, &invalid); err != nil || invalid.Validation.Valid ||
			len(invalid.Validation.Errors) == 0 || len(invalid.Files) != 0 || invalid.Snapshot != nil {
			t.Fatalf("%s: invalid archive should produce a failed check: %v", operation, err)
		}
	}
}
