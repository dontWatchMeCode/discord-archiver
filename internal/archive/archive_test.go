package archive

import (
	"context"
	"database/sql"
	"testing"
)

func TestOpenNormalizesSortableTimestamps(t *testing.T) {
	t.Parallel()

	dbPath := t.TempDir() + "/archive.db"
	store, err := Open(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}

	ctx := context.Background()
	_, err = store.DB.ExecContext(ctx, `
		INSERT INTO guilds (id, name, updated_at) VALUES ('guild-1', 'Guild One', '2026-03-21T10:00:00Z');
		INSERT INTO channels (id, guild_id, name, updated_at) VALUES ('channel-1', 'guild-1', 'general', '2026-03-21T10:00:00Z');
		INSERT INTO users (id, username, updated_at) VALUES ('user-1', 'archiver', '2026-03-21T10:00:00Z');
		INSERT INTO messages (id, channel_id, guild_id, author_id, created_at, first_seen_at, last_seen_at) VALUES ('message-1', 'channel-1', 'guild-1', 'user-1', '2026-03-21T10:11:00Z', '2026-03-21T10:11:00Z', '2026-03-21T10:11:00Z');
		INSERT INTO message_versions (message_id, observed_at, content, raw_json) VALUES ('message-1', '2026-03-21T10:11:00Z', 'older', '{}');
		INSERT INTO message_versions (message_id, observed_at, content, raw_json) VALUES ('message-1', '2026-03-21T10:11:00.1Z', 'newer', '{}');
	`)
	if err != nil {
		store.Close()
		t.Fatalf("seed archive: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}

	store, err = Open(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("reopen archive: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("close reopened archive: %v", err)
		}
	})

	version, err := store.Queries.GetLatestMessageVersion(ctx, "message-1")
	if err != nil {
		t.Fatalf("get latest message version: %v", err)
	}
	if version.Content != "newer" {
		t.Fatalf("expected normalized timestamps to preserve latest version ordering, got %q", version.Content)
	}

	var createdAt string
	if err := store.DB.QueryRowContext(ctx, "SELECT created_at FROM messages WHERE id = ?", "message-1").Scan(&createdAt); err != nil {
		t.Fatalf("read normalized created_at: %v", err)
	}
	if createdAt != "2026-03-21T10:11:00.000000000Z" {
		t.Fatalf("expected normalized created_at, got %q", createdAt)
	}
}

func TestOpenLimitsSQLiteConnections(t *testing.T) {
	t.Parallel()

	store, err := Open(context.Background(), t.TempDir()+"/archive.db")
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("close archive: %v", err)
		}
	})

	stats := store.DB.Stats()
	if stats.MaxOpenConnections != 1 {
		t.Fatalf("expected max open connections 1, got %d", stats.MaxOpenConnections)
	}

	var foreignKeysEnabled int
	conn, err := store.DB.Conn(context.Background())
	if err != nil {
		t.Fatalf("get db connection: %v", err)
	}
	defer conn.Close()
	if err := conn.QueryRowContext(context.Background(), "PRAGMA foreign_keys;").Scan(&foreignKeysEnabled); err != nil {
		t.Fatalf("read foreign_keys pragma: %v", err)
	}
	if foreignKeysEnabled != 1 {
		t.Fatalf("expected foreign keys pragma enabled, got %d", foreignKeysEnabled)
	}

	if _, err := conn.ExecContext(context.Background(), "INSERT INTO messages (id, channel_id, created_at, first_seen_at, last_seen_at) VALUES (?, ?, ?, ?, ?)", "message-orphan", "missing-channel", "2026-03-21T10:11:00.000000000Z", "2026-03-21T10:11:00.000000000Z", "2026-03-21T10:11:00.000000000Z"); err == nil {
		t.Fatalf("expected foreign key violation for orphan message")
	} else if err == sql.ErrNoRows {
		t.Fatalf("expected foreign key violation, got sql.ErrNoRows")
	}
}
