package studioserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/escapist001/shtrikhpara/internal/studio"
)

type diskRepository struct {
	dir   string
	write sync.Mutex
}

func OpenDisk(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "blobs"), 0700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "projects"), 0700); err != nil {
		return nil, err
	}
	return &Store{repository: &diskRepository{dir: dir}}, nil
}

func (d *diskRepository) close() {}

func (d *diskRepository) read(ctx context.Context, id string) (*projectRecord, error) {
	if !studio.SafeID(id) {
		return nil, errNotFound
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(d.projectPath(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	var record projectRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	if record.Project.ID != id {
		return nil, errors.New("stored project has the wrong identity")
	}
	return &record, nil
}

func (d *diskRepository) list(ctx context.Context) ([]*projectRecord, error) {
	files, err := os.ReadDir(filepath.Join(d.dir, "projects"))
	if err != nil {
		return nil, err
	}
	result := make([]*projectRecord, 0, len(files))
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".json" {
			continue
		}
		id := file.Name()[:len(file.Name())-len(".json")]
		record, err := d.read(ctx, id)
		if err != nil {
			return nil, err
		}
		result = append(result, record)
	}
	return result, nil
}

func (d *diskRepository) transact(ctx context.Context, id string, change func(*projectRecord, blobStore) error) error {
	if !studio.SafeID(id) {
		return errNotFound
	}
	d.write.Lock()
	defer d.write.Unlock()
	record, err := d.read(ctx, id)
	if errors.Is(err, errNotFound) {
		record = &projectRecord{}
	} else if err != nil {
		return err
	}
	if err := change(record, d); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return writeAtomic(d.projectPath(id), data)
}

func (d *diskRepository) projectPath(id string) string {
	return filepath.Join(d.dir, "projects", id+".json")
}

func (d *diskRepository) getBlob(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(key) != 64 || !studio.SafeID(key) {
		return nil, errors.New("invalid stored blob digest")
	}
	data, err := os.ReadFile(filepath.Join(d.dir, "blobs", key))
	if err != nil {
		return nil, err
	}
	if digest(data) != key {
		return nil, fmt.Errorf("stored blob %s has a checksum mismatch", key)
	}
	return data, nil
}

func (d *diskRepository) putBlob(ctx context.Context, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	key := digest(data)
	dest := filepath.Join(d.dir, "blobs", key)
	if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
		if err := writeAtomic(dest, data); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	return key, nil
}

func writeAtomic(dest string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(dest), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), dest)
}
