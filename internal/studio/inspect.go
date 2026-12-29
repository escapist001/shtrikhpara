package studio

import (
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
	return BundleReport(data).BundleInspection
}

// BundleReport добавляет к перечню файлов снимок для открытия копии проекта.
func BundleReport(data []byte) BundleVerification {
	snapshot, validation, entries := verifyBundle(data)
	result := BundleVerification{BundleInspection: BundleInspection{
		Validation: validation, Files: make([]BundleEntry, 0, len(entries)),
	}}
	if !validation.Valid {
		return result
	}
	result.Snapshot = &snapshot
	for _, entry := range entries {
		result.Files = append(result.Files, BundleEntry{
			Path: entry.Name, Bytes: entry.UncompressedSize64, CompressedBytes: entry.CompressedSize64,
		})
		result.TotalBytes += entry.UncompressedSize64
		result.CompressedBytes += entry.CompressedSize64
	}
	slices.SortFunc(result.Files, func(a, b BundleEntry) int { return strings.Compare(a.Path, b.Path) })
	return result
}
