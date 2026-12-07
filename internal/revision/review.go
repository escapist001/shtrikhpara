// Package revision verifies explicitly mapped locations in an assembly manual.
package revision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

type Report struct {
	Schema   int      `json:"schema"`
	Project  string   `json:"project"`
	Before   string   `json:"before"`
	After    string   `json:"after"`
	InputSHA InputSHA `json:"inputSha256"`
	Changes  []Change `json:"changes"`
	BOM      []BOMRow `json:"bom"`
	Open     int      `json:"open"`
	Checks   []Check  `json:"checks"`
}

type InputSHA struct {
	Project string `json:"project"`
	Before  string `json:"beforeCsv"`
	After   string `json:"afterCsv"`
}

type Change struct {
	From      string `json:"from"`
	To        string `json:"to"`
	BeforeQty int    `json:"beforeQty"`
	AfterQty  int    `json:"afterQty"`
}

type BOMRow struct {
	Part      string `json:"part"`
	BeforeQty int    `json:"beforeQty"`
	AfterQty  int    `json:"afterQty"`
	State     string `json:"state"`
}

type Check struct {
	ID             string `json:"id"`
	Page           int    `json:"page"`
	Kind           string `json:"kind"`
	Label          string `json:"label"`
	PreviousPart   string `json:"previousPart"`
	CurrentPart    string `json:"currentPart"`
	TargetPart     string `json:"targetPart,omitempty"`
	PreviousQty    int    `json:"previousQty,omitempty"`
	CurrentQty     int    `json:"currentQty,omitempty"`
	TargetQty      int    `json:"targetQty,omitempty"`
	State          string `json:"state"`
	Reason         string `json:"reason,omitempty"`
	PreviousPhoto  string `json:"previousPhoto,omitempty"`
	PreviousSHA256 string `json:"previousSha256,omitempty"`
	Photo          string `json:"photo,omitempty"`
	PhotoSHA256    string `json:"photoSha256,omitempty"`
}

func Evaluate(read ReadFile, decisions []Decision) (Report, error) {
	metadata, err := read("project.json")
	if err != nil {
		return Report{}, fmt.Errorf("project.json: %w", err)
	}
	var input project
	if err := decode(metadata, &input); err != nil {
		return Report{}, fmt.Errorf("project.json: %w", err)
	}
	if input.Title == "" || input.Before == "" || input.After == "" || input.Before == input.After || len(input.References) == 0 {
		return Report{}, errors.New("project.json: project, two distinct revisions and references are required")
	}
	before, beforeBytes, err := readBOM(read, "before.csv")
	if err != nil {
		return Report{}, err
	}
	after, afterBytes, err := readBOM(read, "after.csv")
	if err != nil {
		return Report{}, err
	}

	changes := make([]Change, 0, len(input.Replacements))
	targets := make(map[string]string, len(input.Replacements))
	for _, pair := range input.Replacements {
		if before[pair.From] == 0 || after[pair.From] != 0 || after[pair.To] == 0 || targets[pair.From] != "" {
			return Report{}, fmt.Errorf("project.json: invalid replacement %q → %q", pair.From, pair.To)
		}
		targets[pair.From] = pair.To
		changes = append(changes, Change{pair.From, pair.To, before[pair.From], after[pair.To]})
	}
	slices.SortFunc(changes, func(a, b Change) int { return strings.Compare(a.From, b.From) })

	byID := make(map[string]Decision, len(decisions))
	for _, decision := range decisions {
		if _, exists := byID[decision.Reference]; exists {
			return Report{}, fmt.Errorf("duplicate decision for %q", decision.Reference)
		}
		byID[decision.Reference] = decision
	}
	report := Report{
		Schema: 1, Project: input.Title, Before: input.Before, After: input.After,
		InputSHA: InputSHA{digest(metadata), digest(beforeBytes), digest(afterBytes)},
		Changes:  changes, BOM: diffBOM(before, after), Checks: make([]Check, 0, len(input.References)),
	}
	seen := make(map[string]bool, len(input.References))
	for _, ref := range input.References {
		beforeQty, afterQty := before[ref.Part], after[ref.Part]
		if ref.ID == "" || seen[ref.ID] || ref.Label == "" || ref.Page < 1 || beforeQty == 0 {
			return Report{}, fmt.Errorf("project.json: invalid reference %q", ref.ID)
		}
		decision, chosen := byID[ref.ID]
		if chosen && ref.Kind != "quantity" && afterQty > 0 {
			return Report{}, fmt.Errorf("reference %q is unchanged and needs no decision", ref.ID)
		}
		check, err := review(read, ref, targets[ref.Part], beforeQty, afterQty, decision)
		if err != nil {
			return Report{}, err
		}
		if check.State == "open" {
			report.Open++
		}
		report.Checks = append(report.Checks, check)
		seen[ref.ID] = true
	}
	for _, decision := range decisions {
		if !seen[decision.Reference] {
			return Report{}, fmt.Errorf("decision refers to unknown location %q", decision.Reference)
		}
	}
	slices.SortFunc(report.Checks, func(a, b Check) int { return strings.Compare(a.ID, b.ID) })
	return report, nil
}

func diffBOM(before, after map[string]int) []BOMRow {
	rows := make([]BOMRow, 0, max(len(before), len(after)))
	for part, beforeQty := range before {
		row := BOMRow{Part: part, BeforeQty: beforeQty, AfterQty: after[part]}
		switch {
		case row.AfterQty == 0:
			row.State = "removed"
		case row.AfterQty != row.BeforeQty:
			row.State = "quantity"
		default:
			row.State = "unchanged"
		}
		rows = append(rows, row)
	}
	for part, afterQty := range after {
		if before[part] == 0 {
			rows = append(rows, BOMRow{Part: part, AfterQty: afterQty, State: "added"})
		}
	}
	slices.SortFunc(rows, func(a, b BOMRow) int { return strings.Compare(a.Part, b.Part) })
	return rows
}

func review(read ReadFile, ref reference, target string, beforeQty, afterQty int, decision Decision) (Check, error) {
	check := Check{
		ID: ref.ID, Page: ref.Page, Kind: ref.Kind, Label: ref.Label,
		PreviousPart: ref.Part, CurrentPart: ref.Part, TargetPart: target, State: "open",
	}
	if ref.Kind != "step" && ref.Kind != "photo" && ref.Kind != "quantity" || (ref.Kind == "photo") != (ref.Photo != nil) {
		return Check{}, fmt.Errorf("project.json: invalid kind at %q", ref.ID)
	}
	if ref.Kind == "quantity" {
		if afterQty == 0 || beforeQty == afterQty {
			return Check{}, fmt.Errorf("project.json: invalid quantity reference %q", ref.ID)
		}
		if decision.Photo != "" || decision.SHA256 != "" {
			return Check{}, fmt.Errorf("reference %q does not have a photo", ref.ID)
		}
		check.TargetPart = ref.Part
		check.PreviousQty, check.CurrentQty, check.TargetQty = beforeQty, beforeQty, afterQty
		switch {
		case decision.Reference == "":
			check.Reason = "review_required"
		case decision.Part != ref.Part || decision.Qty != afterQty:
			check.Reason = "wrong_quantity"
		default:
			check.State, check.CurrentQty = "resolved", afterQty
		}
		return check, nil
	}
	if decision.Qty != 0 {
		return Check{}, fmt.Errorf("reference %q does not have a quantity", ref.ID)
	}
	if ref.Photo != nil {
		sum, err := hex.DecodeString(ref.Photo.SHA256)
		if !validPhotoPath(ref.Photo.Before) || !validPhotoPath(ref.Photo.After) ||
			ref.Photo.Before == ref.Photo.After || err != nil || len(sum) != sha256.Size {
			return Check{}, fmt.Errorf("project.json: invalid photo mapping at %q", ref.ID)
		}
		source, err := read(ref.Photo.Before)
		if err != nil {
			return Check{}, fmt.Errorf("%s: %w", ref.Photo.Before, err)
		}
		check.PreviousPhoto, check.PreviousSHA256 = ref.Photo.Before, digest(source)
		check.Photo, check.PhotoSHA256 = check.PreviousPhoto, check.PreviousSHA256
	}
	switch {
	case afterQty > 0:
		check.State = "unchanged"
	case target == "":
		check.Reason = "replacement_missing"
	case decision.Reference == "":
		check.Reason = "review_required"
	case decision.Part != target:
		check.Reason = "wrong_replacement"
	case ref.Photo != nil:
		expected := strings.ToLower(ref.Photo.SHA256)
		if decision.Photo != ref.Photo.After || !strings.EqualFold(decision.SHA256, expected) {
			check.Reason = "photo_not_confirmed"
			break
		}
		file, err := read(decision.Photo)
		if err != nil || digest(file) != expected {
			check.Reason = "photo_hash_mismatch"
			break
		}
		check.State, check.CurrentPart = "resolved", target
		check.Photo, check.PhotoSHA256 = decision.Photo, expected
	default:
		if decision.Photo != "" || decision.SHA256 != "" {
			return Check{}, fmt.Errorf("reference %q does not have a photo", ref.ID)
		}
		check.State, check.CurrentPart = "resolved", target
	}
	return check, nil
}

func (r Report) JSON() ([]byte, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func Render(read ReadFile, decisions []Decision) ([]byte, error) {
	report, err := Evaluate(read, decisions)
	if err != nil {
		return nil, err
	}
	return report.JSON()
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
