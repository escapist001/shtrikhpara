package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/escapist001/shtrikhpara/internal/studio"
)

func runStudio(operation, filename string, check bool) (int, error) {
	input := os.Stdin
	if filename != "-" {
		file, err := os.Open(filename)
		if err != nil {
			return 0, err
		}
		defer file.Close()
		input = file
	}
	data, err := io.ReadAll(io.LimitReader(input, studio.MaxInputBytes+1))
	if err != nil {
		return 0, err
	}
	if len(data) > studio.MaxInputBytes {
		return 0, errors.New("input exceeds 32 MiB")
	}
	result, err := studioResult(operation, data)
	if err != nil {
		return 0, err
	}
	if len(result) > 0 && result[len(result)-1] != '\n' {
		result = append(result, '\n')
	}
	if _, err := os.Stdout.Write(result); err != nil {
		return 0, err
	}
	if check {
		switch operation {
		case "compare":
			var report studio.Report
			if err := json.Unmarshal(result, &report); err != nil {
				return 0, err
			}
			for _, issue := range report.Issues {
				if !issue.Resolved {
					return 1, nil
				}
			}
		case "verify":
			var report studio.Verification
			if err := json.Unmarshal(result, &report); err != nil {
				return 0, err
			}
			if !report.Valid {
				return 1, nil
			}
		case "verify-bundle", "inspect-bundle":
			var report studio.BundleVerification
			if err := json.Unmarshal(result, &report); err != nil {
				return 0, err
			}
			if !report.Validation.Valid {
				return 1, nil
			}
		default:
			return 0, fmt.Errorf("-check is available for compare, verify, verify-bundle and inspect-bundle")
		}
	}
	return 0, nil
}

// Для локального ZIP пропускаем промежуточную копию в base64.
// Повреждённая сигнатура тоже должна дать отчёт, пригодный для -check.
func studioResult(operation string, data []byte) ([]byte, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		switch operation {
		case "inspect-bundle":
			return json.Marshal(studio.InspectBundle(data))
		case "verify-bundle":
			return json.Marshal(studio.BundleReport(data))
		}
	}
	return studio.Execute(operation, data)
}
