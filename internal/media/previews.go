package media

import (
	"context"
	"database/sql"
	"fmt"
)

type linkPreviewImage struct {
	URL                      string
	ImageURL                 string
	ImageSHA256              sql.NullString
	ImageDownloadedAt        sql.NullString
	ImageDownloadAttemptedAt sql.NullString
	FetchedAt                string
}

func (f *Fetcher) FetchLinkPreviewImages(ctx context.Context) (FetchStats, error) {
	items, err := f.listPendingLinkPreviewImages(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending link preview images: %w", err)
	}
	return runPendingDownloads(ctx, items, f.delay, func(item linkPreviewImage) error {
		return f.downloadLinkPreviewImage(ctx, item)
	}, func(item linkPreviewImage, err error) {
		f.logger.Warn("download link preview image failed", "url", item.URL, "image_url", item.ImageURL, "error", err)
	})
}

func (f *Fetcher) listPendingLinkPreviewImages(ctx context.Context) ([]linkPreviewImage, error) {
	rows, err := f.db.QueryContext(ctx, `
		SELECT url, image_url, image_sha256, image_downloaded_at, image_download_attempted_at, fetched_at
		FROM link_previews
		WHERE image_url IS NOT NULL
		  AND image_url != ''
		  AND (image_downloaded_at IS NULL OR image_sha256 IS NULL OR image_sha256 = '')
		  AND (image_download_attempted_at IS NULL OR image_download_attempted_at < fetched_at)
		ORDER BY fetched_at DESC, url
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []linkPreviewImage
	for rows.Next() {
		var item linkPreviewImage
		if err := rows.Scan(
			&item.URL,
			&item.ImageURL,
			&item.ImageSHA256,
			&item.ImageDownloadedAt,
			&item.ImageDownloadAttemptedAt,
			&item.FetchedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (f *Fetcher) downloadLinkPreviewImage(ctx context.Context, item linkPreviewImage) error {
	return f.downloadAsset(
		ctx,
		item.ImageURL,
		"retrying link preview image download",
		"url",
		item.URL,
		[]any{"url", item.URL},
		func() error {
			_, err := f.db.ExecContext(ctx,
				"UPDATE link_previews SET image_download_attempted_at = ? WHERE url = ?",
				nowText(), item.URL,
			)
			return err
		},
		func(result downloadResult) error {
			_, err := f.db.ExecContext(ctx,
				"UPDATE link_previews SET image_downloaded_at = ?, image_sha256 = ? WHERE url = ?",
				nowText(), result.sha256Hash, item.URL,
			)
			if err != nil {
				return fmt.Errorf("mark link preview image downloaded: %w", err)
			}
			f.logger.Info("downloaded link preview image", "url", item.URL, "sha256", result.sha256Hash)
			return nil
		},
	)
}

func (f *Fetcher) ClearLinkPreviewImages(ctx context.Context) (int64, error) {
	result, err := f.db.ExecContext(ctx, `
		UPDATE link_previews
		SET image_sha256 = NULL,
		    image_downloaded_at = NULL,
		    image_download_attempted_at = NULL
		WHERE image_sha256 IS NOT NULL
		   OR image_downloaded_at IS NOT NULL
		   OR image_download_attempted_at IS NOT NULL
	`)
	if err != nil {
		return 0, fmt.Errorf("clear link preview image cache: %w", err)
	}

	cleared, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count cleared link preview images: %w", err)
	}

	if _, err := f.RemoveOrphans(ctx); err != nil {
		return cleared, fmt.Errorf("remove orphaned preview image blobs: %w", err)
	}

	return cleared, nil
}

func (f *Fetcher) ClearLinkPreviews(ctx context.Context) (int64, error) {
	result, err := f.db.ExecContext(ctx, `DELETE FROM link_previews`)
	if err != nil {
		return 0, fmt.Errorf("clear link previews: %w", err)
	}

	cleared, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count cleared link previews: %w", err)
	}

	if _, err := f.RemoveOrphans(ctx); err != nil {
		return cleared, fmt.Errorf("remove orphaned preview blobs: %w", err)
	}

	return cleared, nil
}
