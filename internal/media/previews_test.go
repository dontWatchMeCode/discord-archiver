package media

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
)

func TestFetchLinkPreviewImagesDownloadsAndMarksCached(t *testing.T) {
	t.Parallel()

	store := openTestArchive(t)
	mediaDir := t.TempDir()

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("png-bytes"))
	}))
	t.Cleanup(remote.Close)

	if _, err := store.DB.ExecContext(context.Background(), `
		INSERT INTO link_previews (url, image_url, fetched_at)
		VALUES (?, ?, ?)
	`, "https://example.com/post/1", remote.URL+"/preview.png", "2026-03-21T10:15:00Z"); err != nil {
		t.Fatalf("insert link preview: %v", err)
	}

	fetcher := NewFetcher(slog.Default(), store.DB, mediaDir, 0, 0, "")
	fetcher.client = remote.Client()

	stats, err := fetcher.FetchLinkPreviewImages(context.Background())
	if err != nil {
		t.Fatalf("fetch link preview images: %v", err)
	}
	if stats.Total != 1 || stats.Downloaded != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	var sha256Hash, downloadedAt sql.NullString
	if err := store.DB.QueryRowContext(context.Background(), `
		SELECT image_sha256, image_downloaded_at
		FROM link_previews
		WHERE url = ?
	`, "https://example.com/post/1").Scan(&sha256Hash, &downloadedAt); err != nil {
		t.Fatalf("load cached preview image: %v", err)
	}
	if !sha256Hash.Valid || sha256Hash.String == "" {
		t.Fatalf("expected image sha256 to be stored, got %v", sha256Hash)
	}
	if !downloadedAt.Valid {
		t.Fatalf("expected image_downloaded_at to be stored")
	}

	blobPath := filepath.Join(mediaDir, "sha256", sha256Hash.String[:2], sha256Hash.String)
	if _, err := os.Stat(blobPath); err != nil {
		t.Fatalf("expected cached preview image blob: %v", err)
	}
}

func TestClearLinkPreviewImagesClearsDBStateAndRemovesBlob(t *testing.T) {
	t.Parallel()

	store := openTestArchive(t)
	mediaDir := t.TempDir()
	hash := "previewhash"
	blobPath := filepath.Join(mediaDir, "sha256", hash[:2], hash)
	if err := os.MkdirAll(filepath.Dir(blobPath), 0o755); err != nil {
		t.Fatalf("create blob dir: %v", err)
	}
	if err := os.WriteFile(blobPath, []byte("preview-bytes"), 0o644); err != nil {
		t.Fatalf("write blob: %v", err)
	}

	if _, err := store.DB.ExecContext(context.Background(), `
		INSERT INTO link_previews (url, image_url, image_sha256, image_downloaded_at, image_download_attempted_at, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, "https://example.com/post/1", "https://cdn.example/preview.png", hash, "2026-03-21T10:16:00Z", "2026-03-21T10:15:30Z", "2026-03-21T10:15:00Z"); err != nil {
		t.Fatalf("insert cached link preview: %v", err)
	}

	fetcher := NewFetcher(slog.Default(), store.DB, mediaDir, 0, 0, "")
	cleared, err := fetcher.ClearLinkPreviewImages(context.Background())
	if err != nil {
		t.Fatalf("clear link preview images: %v", err)
	}
	if cleared != 1 {
		t.Fatalf("expected 1 cleared preview image row, got %d", cleared)
	}

	var imageSHA256, downloadedAt, attemptedAt sql.NullString
	if err := store.DB.QueryRowContext(context.Background(), `
		SELECT image_sha256, image_downloaded_at, image_download_attempted_at
		FROM link_previews
		WHERE url = ?
	`, "https://example.com/post/1").Scan(&imageSHA256, &downloadedAt, &attemptedAt); err != nil {
		t.Fatalf("load cleared link preview: %v", err)
	}
	if imageSHA256.Valid || downloadedAt.Valid || attemptedAt.Valid {
		t.Fatalf("expected preview image cache fields cleared, got sha=%v downloaded=%v attempted=%v", imageSHA256, downloadedAt, attemptedAt)
	}

	if _, err := os.Stat(blobPath); !os.IsNotExist(err) {
		t.Fatalf("expected orphaned preview blob removed, got err=%v", err)
	}
}

func TestClearLinkPreviewsDeletesRowsAndRemovesBlob(t *testing.T) {
	t.Parallel()

	store := openTestArchive(t)
	mediaDir := t.TempDir()
	hash := "previewhash"
	blobPath := filepath.Join(mediaDir, "sha256", hash[:2], hash)
	if err := os.MkdirAll(filepath.Dir(blobPath), 0o755); err != nil {
		t.Fatalf("create blob dir: %v", err)
	}
	if err := os.WriteFile(blobPath, []byte("preview-bytes"), 0o644); err != nil {
		t.Fatalf("write blob: %v", err)
	}

	if _, err := store.DB.ExecContext(context.Background(), `
		INSERT INTO link_previews (url, title, description, image_url, image_sha256, image_downloaded_at, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, "https://example.com/post/1", "Preview title", "Preview body", "https://cdn.example/preview.png", hash, "2026-03-21T10:16:00Z", "2026-03-21T10:15:00Z"); err != nil {
		t.Fatalf("insert link preview: %v", err)
	}

	fetcher := NewFetcher(slog.Default(), store.DB, mediaDir, 0, 0, "")
	cleared, err := fetcher.ClearLinkPreviews(context.Background())
	if err != nil {
		t.Fatalf("clear link previews: %v", err)
	}
	if cleared != 1 {
		t.Fatalf("expected 1 cleared preview row, got %d", cleared)
	}

	var remaining int
	if err := store.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM link_previews`).Scan(&remaining); err != nil {
		t.Fatalf("count remaining link previews: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected no remaining link previews, got %d", remaining)
	}

	if _, err := os.Stat(blobPath); !os.IsNotExist(err) {
		t.Fatalf("expected orphaned preview blob removed, got err=%v", err)
	}
}

func openTestArchive(t *testing.T) *archive.Archive {
	t.Helper()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	return store
}
