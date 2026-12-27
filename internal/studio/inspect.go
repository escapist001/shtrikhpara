package studio

import (
	"archive/zip"
	"bytes"
	"slices"
	"strings"
)

type BundleEntry struct {
	Path            string `json:"path"`
	Bytes           uint64 `json:"bytes"`
	CompressedBytes uint64 `json:"compressedBytes"`
}

type BundleInspection struct {
	Validation      Verification  `json:"validation"`
	Files           []BundleEntry `json:"files"`
	TotalBytes      uint64        `json:"totalBytes"`
	CompressedBytes uint64        `json:"compressedBytes"`
}

// InspectBundle показывает состав проверенного выпуска без распаковки на диск.
// Содержимое недействительного архива не выдаётся как доверенный перечень файлов.
func InspectBundle(data []byte) BundleInspection {
	_, validation := VerifyBundle(data)
	result := BundleInspection{Validation: validation, Files: []BundleEntry{}}
	if !validation.Valid {
		return result
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		result.Validation.Valid = false
		result.Validation.Errors = append(result.Validation.Errors, "cannot inspect ZIP")
		return result
	}
	for _, entry := range reader.File {
		result.Files = append(result.Files, BundleEntry{
			Path: entry.Name, Bytes: entry.UncompressedSize64, CompressedBytes: entry.CompressedSize64,
		})
		result.TotalBytes += entry.UncompressedSize64
		result.CompressedBytes += entry.CompressedSize64
	}
	slices.SortFunc(result.Files, func(a, b BundleEntry) int { return strings.Compare(a.Path, b.Path) })
	return result
}
