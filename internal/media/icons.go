package media

import (
	"context"
	"fmt"

	"github.com/dontWatchMeCode/discord-archiver/internal/db"
)

func (f *Fetcher) FetchGuildIcons(ctx context.Context) (FetchStats, error) {
	icons, err := f.queries.ListPendingGuildIcons(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending guild icons: %w", err)
	}
	return runPendingDownloads(ctx, icons, f.delay, func(icon db.GuildIcon) error {
		return f.downloadGuildIcon(ctx, icon)
	}, func(icon db.GuildIcon, err error) {
		f.logger.Warn("download guild icon failed", "guild_id", icon.GuildID, "error", err)
	})
}

func (f *Fetcher) FetchUserAvatars(ctx context.Context) (FetchStats, error) {
	avatars, err := f.queries.ListPendingUserAvatars(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending user avatars: %w", err)
	}
	return runPendingDownloads(ctx, avatars, f.delay, func(avatar db.UserAvatar) error {
		return f.downloadUserAvatar(ctx, avatar)
	}, func(avatar db.UserAvatar, err error) {
		f.logger.Warn("download user avatar failed", "user_id", avatar.UserID, "error", err)
	})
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
				nowText(), icon.GuildID,
			)
			return err
		},
		func(result downloadResult) error {
			if err := f.queries.MarkGuildIconDownloaded(ctx, db.MarkGuildIconDownloadedParams{
				DownloadedAt: nullString(nowText()),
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
				nowText(), avatar.UserID,
			)
			return err
		},
		func(result downloadResult) error {
			if err := f.queries.MarkUserAvatarDownloaded(ctx, db.MarkUserAvatarDownloadedParams{
				DownloadedAt: nullString(nowText()),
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
