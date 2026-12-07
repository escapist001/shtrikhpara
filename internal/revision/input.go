package revision

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
)

// ReadFile reads a project-relative file. The CLI and the browser supply their own reader.
type ReadFile func(name string) ([]byte, error)

type Decision struct {
	Reference string `json:"reference"`
	Part      string `json:"part"`
	Qty       int    `json:"qty,omitempty"`
	Photo     string `json:"photo,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
}

type project struct {
	Title        string        `json:"title"`
	Before       string        `json:"before"`
	After        string        `json:"after"`
	Replacements []replacement `json:"replacements"`
	References   []reference   `json:"references"`
}

type replacement struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type reference struct {
	ID    string    `json:"id"`
	Page  int       `json:"page"`
	Kind  string    `json:"kind"`
	Label string    `json:"label"`
	Part  string    `json:"part"`
	Photo *photoSet `json:"photo,omitempty"`
}

type photoSet struct {
	Before string `json:"before"`
	After  string `json:"after"`
	SHA256 string `json:"sha256"`
}

func DecodeDecisions(data []byte) ([]Decision, error) {
	var decisions []Decision
	if err := decode(data, &decisions); err != nil {
		return nil, fmt.Errorf("decisions: %w", err)
	}
	return decisions, nil
}

func decode(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("expected a single JSON value")
	}
	return nil
}

func readBOM(read ReadFile, name string) (map[string]int, []byte, error) {
	data, err := read(name)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", name, err)
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	reader.FieldsPerRecord = 2
	header, err := reader.Read()
	if err != nil || header[0] != "part_id" || header[1] != "qty" {
		return nil, nil, fmt.Errorf("%s: expected columns part_id,qty", name)
	}
	parts := make(map[string]int)
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return parts, data, nil
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", name, err)
		}
		id := strings.TrimSpace(record[0])
		quantity, err := strconv.Atoi(strings.TrimSpace(record[1]))
		if id == "" || err != nil || quantity <= 0 {
			return nil, nil, fmt.Errorf("%s: invalid part or quantity for %q", name, id)
		}
		if parts[id] > 0 {
			return nil, nil, fmt.Errorf("%s: duplicate part %q", name, id)
		}
		parts[id] = quantity
	}
}

func validPhotoPath(name string) bool {
	return fs.ValidPath(name) && strings.HasPrefix(name, "media/")
}
