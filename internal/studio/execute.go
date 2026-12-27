package studio

import (
	"encoding/json"
	"errors"
	"fmt"
)

func Execute(operation string, data []byte) ([]byte, error) {
	switch operation {
	case "compare", "release":
		var input CompareInput
		if err := Decode(data, &input); err != nil {
			return nil, err
		}
		if operation == "release" {
			return BuildManifest(input)
		}
		report, err := Compare(input)
		if err != nil {
			return nil, err
		}
		return json.Marshal(report)
	case "bundle":
		input, err := decodeBundleInput(data)
		if err != nil {
			return nil, err
		}
		_, bundle, err := BuildPackage(input)
		if err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			Data []byte `json:"data"`
		}{bundle})
	case "csv":
		var input CSVInput
		if err := Decode(data, &input); err != nil {
			return nil, err
		}
		parts, err := ParseCSV(input)
		if err != nil {
			return nil, err
		}
		return json.Marshal(parts)
	case "verify":
		return json.Marshal(VerifyManifest(data))
	case "verify-bundle", "inspect-bundle":
		var input struct {
			Data []byte `json:"data"`
		}
		if err := DecodeArchiveEnvelope(data, &input); err != nil {
			return nil, err
		}
		if operation == "inspect-bundle" {
			return json.Marshal(InspectBundle(input.Data))
		}
		snapshot, result := VerifyBundle(input.Data)
		output := BundleVerification{Validation: result}
		if result.Valid {
			output.Snapshot = &snapshot
		}
		return json.Marshal(output)
	default:
		return nil, fmt.Errorf("unknown studio operation %q", operation)
	}
}

func decodeBundleInput(data []byte) (CompareInput, error) {
	var input CompareInput
	if err := Decode(data, &input); err == nil {
		return input, nil
	}
	manifest, verification := verifyManifest(data)
	if !verification.Valid {
		return CompareInput{}, errors.Join(errors.New("bundle input must be a comparison request or a valid manifest"), errors.New(verification.Errors[0]))
	}
	return manifest.Snapshot, nil
}

func DecodeArchiveEnvelope(data []byte, target any) error {
	return decodeSized(data, target, MaxInputBytes*4/3+1024)
}
