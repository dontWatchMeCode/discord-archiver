package media

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

type OrphanStats struct {
	TotalFiles  int
	Orphans     []string
	OrphanCount int
}

func (f *Fetcher) FindOrphans(ctx context.Context) (OrphanStats, error) {
	stats := OrphanStats{}

	dbHashes, err := f.loadAllSHA256(ctx)
	if err != nil {
		return stats, fmt.Errorf("get all sha256: %w", err)
	}

	hashSet := make(map[string]struct{}, len(dbHashes))
	for _, row := range dbHashes {
		if row.Valid && row.String != "" {
			hashSet[row.String] = struct{}{}
		}
	}

	sha256Dir := filepath.Join(f.mediaDir, "sha256")
	if _, err := os.Stat(sha256Dir); os.IsNotExist(err) {
		return stats, nil
	}

	err = filepath.WalkDir(sha256Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}

		stats.TotalFiles++
		hash := d.Name()
		if _, exists := hashSet[hash]; !exists {
			stats.Orphans = append(stats.Orphans, path)
			stats.OrphanCount++
		}
		return nil
	})
	if err != nil {
		return stats, fmt.Errorf("walk media dir: %w", err)
	}

	return stats, nil
}

func (f *Fetcher) loadAllSHA256(ctx context.Context) ([]sql.NullString, error) {
	rows, err := f.db.QueryContext(ctx, `
		SELECT sha256 FROM attachments WHERE sha256 IS NOT NULL AND sha256 != ''
		UNION
		SELECT sha256 FROM guild_icons WHERE sha256 IS NOT NULL AND sha256 != ''
		UNION
		SELECT sha256 FROM user_avatars WHERE sha256 IS NOT NULL AND sha256 != ''
		UNION
		SELECT image_sha256 FROM link_previews WHERE image_sha256 IS NOT NULL AND image_sha256 != ''
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hashes []sql.NullString
	for rows.Next() {
		var hash sql.NullString
		if err := rows.Scan(&hash); err != nil {
			return nil, err
		}
		hashes = append(hashes, hash)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return hashes, nil
}

func (f *Fetcher) RemoveOrphans(ctx context.Context) (int, error) {
	stats, err := f.FindOrphans(ctx)
	if err != nil {
		return 0, err
	}

	removed := 0
	sha256Dir := filepath.Join(f.mediaDir, "sha256")

	for _, orphan := range stats.Orphans {
		if err := os.Remove(orphan); err != nil {
			f.logger.Warn("remove orphan failed", "path", orphan, "error", err)
			continue
		}
		removed++

		parent := filepath.Dir(orphan)
		if parent != sha256Dir {
			entries, err := os.ReadDir(parent)
			if err == nil && len(entries) == 0 {
				os.Remove(parent)
			}
		}
	}

	entries, err := os.ReadDir(sha256Dir)
	if err == nil && len(entries) == 0 {
		os.Remove(sha256Dir)
	}

	return removed, nil
}
