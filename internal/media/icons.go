package media

import (
	"context"
	"fmt"
	"time"

	"github.com/dontWatchMeCode/discord-archiver/internal/db"
)

func (f *Fetcher) FetchGuildIcons(ctx context.Context) (FetchStats, error) {
	icons, err := f.queries.ListPendingGuildIcons(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending guild icons: %w", err)
	}
	return fetchPendingItems(icons, f.delay, func(icon db.GuildIcon) error {
		if err := f.downloadGuildIcon(ctx, icon); err != nil {
			f.logger.Warn("download guild icon failed", "guild_id", icon.GuildID, "error", err)
			return err
		}
		return nil
	}), nil
}

func (f *Fetcher) FetchUserAvatars(ctx context.Context) (FetchStats, error) {
	avatars, err := f.queries.ListPendingUserAvatars(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending user avatars: %w", err)
	}
	return fetchPendingItems(avatars, f.delay, func(avatar db.UserAvatar) error {
		if err := f.downloadUserAvatar(ctx, avatar); err != nil {
			f.logger.Warn("download user avatar failed", "user_id", avatar.UserID, "error", err)
			return err
		}
		return nil
	}), nil
}

func (f *Fetcher) downloadGuildIcon(ctx context.Context, icon db.GuildIcon) error {
	return f.downloadAsset(
		ctx,
		icon.IconUrl,
		"retrying guild icon download",
		"guild_id",
		icon.GuildID,
		[]any{"guild_id", icon.GuildID},
		func() error {
			_, err := f.db.ExecContext(ctx,
				"UPDATE guild_icons SET download_attempted_at = ? WHERE guild_id = ?",
				time.Now().UTC().Format(time.RFC3339Nano), icon.GuildID,
			)
			return err
		},
		func(result downloadResult) error {
			if err := f.queries.MarkGuildIconDownloaded(ctx, db.MarkGuildIconDownloadedParams{
				DownloadedAt: nullString(time.Now().UTC().Format(time.RFC3339Nano)),
				Sha256:       nullString(result.sha256Hash),
				GuildID:      icon.GuildID,
			}); err != nil {
				return fmt.Errorf("mark guild icon downloaded: %w", err)
			}
			f.logger.Info("downloaded guild icon", "guild_id", icon.GuildID)
			return nil
		},
	)
}

func (f *Fetcher) downloadUserAvatar(ctx context.Context, avatar db.UserAvatar) error {
	return f.downloadAsset(
		ctx,
		avatar.AvatarUrl,
		"retrying user avatar download",
		"user_id",
		avatar.UserID,
		[]any{"user_id", avatar.UserID},
		func() error {
			_, err := f.db.ExecContext(ctx,
				"UPDATE user_avatars SET download_attempted_at = ? WHERE user_id = ?",
				time.Now().UTC().Format(time.RFC3339Nano), avatar.UserID,
			)
			return err
		},
		func(result downloadResult) error {
			if err := f.queries.MarkUserAvatarDownloaded(ctx, db.MarkUserAvatarDownloadedParams{
				DownloadedAt: nullString(time.Now().UTC().Format(time.RFC3339Nano)),
				Sha256:       nullString(result.sha256Hash),
				UserID:       avatar.UserID,
			}); err != nil {
				return fmt.Errorf("mark user avatar downloaded: %w", err)
			}
			f.logger.Info("downloaded user avatar", "user_id", avatar.UserID)
			return nil
		},
	)
}
