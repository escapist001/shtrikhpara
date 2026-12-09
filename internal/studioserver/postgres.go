package studioserver

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/escapist001/shtrikhpara/internal/studio"
)

//go:embed migrations/001_initial.sql
var initialSQL string

type dbExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type pgBlobs struct{ executor dbExecutor }
type pgRepository struct {
	pgBlobs
	db *sql.DB
}

func OpenPostgres(ctx context.Context, connection string) (*Store, error) {
	db, err := sql.Open("pgx", connection)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(4)
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("studio database: %w", err)
	}
	return &Store{repository: &pgRepository{pgBlobs{db}, db}}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(383689241)"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, initialSQL); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *pgRepository) close() { p.db.Close() }

func (p *pgRepository) read(ctx context.Context, id string) (*projectRecord, error) {
	return readRecord(p.db.QueryRowContext(ctx, "SELECT snapshot FROM studio_projects WHERE id = $1", id))
}

func (p *pgRepository) list(ctx context.Context) ([]*projectRecord, error) {
	rows, err := p.db.QueryContext(ctx, "SELECT snapshot FROM studio_projects ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []*projectRecord{}
	for rows.Next() {
		record, err := readRecord(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, record)
	}
	return result, rows.Err()
}

func readRecord(row interface{ Scan(...any) error }) (*projectRecord, error) {
	var raw []byte
	err := row.Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	var record projectRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	return &record, nil
}

func (p *pgRepository) transact(ctx context.Context, id string, change func(*projectRecord, blobStore) error) error {
	if !studio.SafeID(id) {
		return errNotFound
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "INSERT INTO studio_projects(id,snapshot) VALUES ($1,'{}') ON CONFLICT (id) DO NOTHING", id); err != nil {
		return err
	}
	record, err := readRecord(tx.QueryRowContext(ctx, "SELECT snapshot FROM studio_projects WHERE id = $1 FOR UPDATE", id))
	if err != nil {
		return err
	}
	if err := change(record, pgBlobs{tx}); err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE studio_projects SET snapshot = $2::jsonb WHERE id = $1", id, string(data)); err != nil {
		return err
	}
	return tx.Commit()
}

func (p pgBlobs) getBlob(ctx context.Context, key string) ([]byte, error) {
	var data []byte
	if err := p.executor.QueryRowContext(ctx, "SELECT payload FROM studio_blobs WHERE digest = $1", key).Scan(&data); err != nil {
		return nil, err
	}
	if digest(data) != key {
		return nil, fmt.Errorf("stored blob %s has a checksum mismatch", key)
	}
	return data, nil
}

func (p pgBlobs) putBlob(ctx context.Context, data []byte) (string, error) {
	key := digest(data)
	_, err := p.executor.ExecContext(ctx, "INSERT INTO studio_blobs(digest,payload) VALUES ($1,$2) ON CONFLICT (digest) DO NOTHING", key, data)
	return key, err
}
