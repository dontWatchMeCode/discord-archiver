package archive

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/Roachbones/discordless/discordless-go/internal/db"
)

//go:embed schema.sql
var schemaFS embed.FS

type Archive struct {
	DB      *sql.DB
	Queries *db.Queries
}

func Open(ctx context.Context, path string) (*Archive, error) {
	if err := ensureParentDir(path); err != nil {
		return nil, err
	}

	database, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	if _, err := database.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
		database.Close()
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}

	if _, err := database.ExecContext(ctx, "PRAGMA journal_mode = WAL;"); err != nil {
		database.Close()
		return nil, fmt.Errorf("enable wal mode: %w", err)
	}

	if err := applySchema(ctx, database); err != nil {
		database.Close()
		return nil, err
	}

	return &Archive{
		DB:      database,
		Queries: db.New(database),
	}, nil
}

func (a *Archive) Close() error {
	if a == nil || a.DB == nil {
		return nil
	}
	return a.DB.Close()
}

func applySchema(ctx context.Context, database *sql.DB) error {
	content, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return fmt.Errorf("read embedded schema: %w", err)
	}

	if _, err := database.ExecContext(ctx, string(content)); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

func ensureParentDir(path string) error {
	parent := filepath.Dir(path)
	if err := osMkdirAll(parent); err != nil {
		return fmt.Errorf("create database directory: %w", err)
	}
	return nil
}

var osMkdirAll = func(path string) error {
	return os.MkdirAll(path, 0o755)
}
