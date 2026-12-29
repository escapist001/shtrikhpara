package studio

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

const PackageFormat = "shtrikhpara-studio/1"

type Manifest struct {
	Format   string       `json:"format"`
	Project  string       `json:"project"`
	From     string       `json:"from"`
	To       string       `json:"to"`
	Changes  []Change     `json:"changes"`
	Issues   []Issue      `json:"issues"`
	Files    []FileRecord `json:"files"`
	Snapshot CompareInput `json:"snapshot"`
	Checksum string       `json:"checksum,omitempty"`
}

type FileRecord struct {
	Path   string `json:"io/fs"`
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
}

type Verification struct {
	Valid   bool     `json:"valid"`
	Format  string   `json:"format"`
	Project string   `json:"project"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Errors  []string `json:"errors"`
}

type BundleVerification struct {
	BundleInspection
	Snapshot *CompareInput `json:"snapshot,omitempty"`
}

func BuildManifest(input CompareInput) ([]byte, error) {
	manifest, _, err := assemble(input)
	return manifest, err
}

func BuildPackage(input CompareInput) ([]byte, []byte, error) {
	manifest, files, err := assemble(input)
	if err != nil {
		return nil, nil, err
	}
	var bundle bytes.Buffer
	writer := zip.NewWriter(&bundle)
	files["manifest.json"] = manifest
	for _, name := range sortedNames(files) {
		entry, err := writer.Create(name)
		if err != nil {
			return nil, nil, err
		}
		if _, err := entry.Write(files[name]); err != nil {
			return nil, nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, nil, err
	}
	if bundle.Len() > MaxInputBytes {
		return nil, nil, errors.New("release archive exceeds 32 MiB")
	}
	return manifest, bundle.Bytes(), nil
}

func assemble(input CompareInput) ([]byte, map[string][]byte, error) {
	before, after, err := selectedRevisions(input)
	if err != nil {
		return nil, nil, err
	}
	report, err := Compare(input)
	if err != nil {
		return nil, nil, err
	}
	decisions := map[string]Decision{}
	for _, issue := range report.Issues {
		if !issue.Resolved {
			return nil, nil, fmt.Errorf("release blocked by %s: %s", issue.ID, issue.Detail)
		}
		decisions[issue.ID] = input.Project.Decisions[issue.ID]
	}
	files, err := packageFiles(input.Project.Title, before, after)
	if err != nil {
		return nil, nil, err
	}
	snapshot := CompareInput{Project: Project{
		ID: input.Project.ID, Title: input.Project.Title, Scene: input.Project.Scene,
		Revisions: []Revision{before, after}, Decisions: decisions,
	}, From: before.ID, To: after.ID}
	manifest := Manifest{
		Format: PackageFormat, Project: input.Project.ID, From: before.ID, To: after.ID,
		Changes: report.Changes, Issues: report.Issues,
		Snapshot: snapshot, Files: make([]FileRecord, 0, len(files)),
	}
	for _, name := range sortedNames(files) {
		manifest.Files = append(manifest.Files, FileRecord{Path: name, SHA256: hash(files[name]), Size: len(files[name])})
	}
	manifest.Checksum = fingerprint(manifest)
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	data = append(data, '\n')
	totalSize := len(data)
	for _, content := range files {
		totalSize += len(content)
	}
	if totalSize > MaxInputBytes {
		return nil, nil, errors.New("release contents exceed 32 MiB")
	}
	return data, files, nil
}

func VerifyManifest(data []byte) Verification {
	_, result := verifyManifest(data)
	return result
}

func verifyManifest(data []byte) (Manifest, Verification) {
	var manifest Manifest
	result := Verification{Errors: []string{}}
	if err := Decode(data, &manifest); err != nil {
		result.Errors = append(result.Errors, "manifest.json: "+err.Error())
		return manifest, result
	}
	result.Format, result.Project, result.From, result.To = manifest.Format, manifest.Project, manifest.From, manifest.To
	if manifest.Format != PackageFormat {
		result.Errors = append(result.Errors, "manifest.json: unsupported package format")
		return manifest, result
	}
	checksum := manifest.Checksum
	manifest.Checksum = ""
	if !validDigest(checksum) || fingerprint(manifest) != checksum {
		result.Errors = append(result.Errors, "manifest.json: SHA-256 checksum mismatch")
	}
	manifest.Checksum = checksum
	canonical, err := BuildManifest(manifest.Snapshot)
	if err != nil {
		result.Errors = append(result.Errors, "manifest.json: reproducibility check failed: "+err.Error())
	} else {
		normalized, marshalErr := json.MarshalIndent(manifest, "", "  ")
		if marshalErr != nil || !bytes.Equal(bytes.TrimSpace(canonical), normalized) {
			result.Errors = append(result.Errors, "manifest.json: calculated release differs from snapshot")
		}
	}
	result.Valid = len(result.Errors) == 0
	return manifest, result
}

func VerifyBundle(data []byte) (CompareInput, Verification) {
	snapshot, validation, _ := verifyBundle(data)
	return snapshot, validation
}

// Список записей отдаём только после проверки всех файлов. Для просмотра
// выпуска в браузере не придётся повторно читать каталог ZIP.
func verifyBundle(data []byte) (CompareInput, Verification, []*zip.File) {
	result := Verification{Errors: []string{}}
	fail := func(problem string) (CompareInput, Verification, []*zip.File) {
		result.Valid = false
		result.Errors = append(result.Errors, problem)
		return CompareInput{}, result, nil
	}
	if len(data) > MaxInputBytes {
		return fail("archive exceeds 32 MiB")
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(reader.File) > 1010 {
		return fail("invalid ZIP or too many archive entries")
	}
	fragments := map[string]*zip.File{}
	var totalSize uint64
	for _, entry := range reader.File {
		if !fs.ValidPath(entry.Name) || strings.ContainsAny(entry.Name, "\\:\x00") || !entry.Mode().IsRegular() {
			return fail("unsupported archive entry " + entry.Name)
		}
		if _, exists := fragments[entry.Name]; exists {
			return fail("duplicate archive entry " + entry.Name)
		}
		if entry.UncompressedSize64 > MaxInputBytes || totalSize+entry.UncompressedSize64 > MaxInputBytes {
			return fail("archive contents exceed 32 MiB")
		}
		totalSize += entry.UncompressedSize64
		fragments[entry.Name] = entry
	}
	manifestEntry, exists := fragments["manifest.json"]
	if !exists {
		return fail("missing file manifest.json")
	}
	manifestBytes, err := readZipEntry(manifestEntry)
	if err != nil {
		return fail("cannot read manifest.json")
	}
	manifest, result := verifyManifest(manifestBytes)
	if !result.Valid {
		return CompareInput{}, result, nil
	}
	delete(fragments, "manifest.json")
	for _, expected := range manifest.Files {
		entry, exists := fragments[expected.Path]
		if !exists {
			result.Errors = append(result.Errors, "missing file "+expected.Path)
			continue
		}
		delete(fragments, expected.Path)
		content, err := readZipEntry(entry)
		if err != nil || len(content) != expected.Size || hash(content) != expected.SHA256 {
			result.Errors = append(result.Errors, "changed file "+expected.Path)
		}
	}
	for _, unexpected := range sortedNames(fragments) {
		result.Errors = append(result.Errors, "unexpected file "+unexpected)
	}
	result.Valid = len(result.Errors) == 0
	if !result.Valid {
		return CompareInput{}, result, nil
	}
	return manifest.Snapshot, result, reader.File
}

func readZipEntry(entry *zip.File) ([]byte, error) {
	reader, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(io.LimitReader(reader, int64(entry.UncompressedSize64)+1))
}

func packageFiles(title string, before, after Revision) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, revision := range []Revision{before, after} {
		csv, err := normalizedCSV(revision.BOM)
		if err != nil {
			return nil, err
		}
		files["normalized/"+revision.ID+".csv"] = csv
		source := csv
		if revision.SourceCSV != "" {
			source = []byte(revision.SourceCSV)
		}
		files["source/"+revision.ID+".csv"] = source
		for _, asset := range revision.Assets {
			if len(asset.Data) > 0 {
				files["assets/"+hash(asset.Data)] = asset.Data
			}
		}
	}
	var html bytes.Buffer
	document := struct {
		Title    string
		Revision Revision
		Assets   map[string]Asset
	}{title, after, byID(after.Assets, func(a Asset) string { return a.ID })}
	if err := instruction.Execute(&html, document); err != nil {
		return nil, err
	}
	files["instruction.html"] = html.Bytes()
	return files, nil
}

func normalizedCSV(parts []Part) ([]byte, error) {
	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	rows := [][]string{{"sku", "name", "quantity", "install", "spare"}}
	ordered := append([]Part{}, parts...)
	slices.SortFunc(ordered, func(a, b Part) int { return strings.Compare(a.SKU, b.SKU) })
	for _, part := range ordered {
		install, spare := "", ""
		if part.Install != nil {
			install = strconv.Itoa(*part.Install)
		}
		if part.Spare != nil {
			spare = strconv.Itoa(*part.Spare)
		}
		rows = append(rows, []string{part.SKU, part.Name, strconv.Itoa(part.Quantity), install, spare})
	}
	if err := writer.WriteAll(rows); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func sortedNames[T any](items map[string]T) []string {
	names := make([]string, 0, len(items))
	for name := range items {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

var instruction = template.Must(template.New("instruction").Funcs(template.FuncMap{"sha256": hash}).Parse(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}} · {{.Revision.ID}}</title>
<style>body{margin:2rem auto;padding:0 1rem;max-width:48rem;font:1rem/1.5 system-ui;color:#222}li{margin-bottom:1.5rem}h2{margin-bottom:.2rem}code{overflow-wrap:anywhere}</style></head>
<body><main><h1>{{.Title}} · {{.Revision.ID}}</h1><ol>
{{range .Revision.Steps}}<li><h2>{{.Title}}</h2><p>{{.Text}}</p>{{if .SKU}}<p>Артикул <code>{{.SKU}}</code> · {{.Quantity}} шт.</p>{{end}}
{{if .Asset}}{{with index $.Assets .Asset}}{{if .Data}}<p><a download="{{.Name}}" href="assets/{{sha256 .Data}}">{{.Name}}</a></p>{{else}}<p>{{.Name}}</p>{{end}}{{end}}{{end}}</li>
{{end}}</ol></main></body></html>
`))
