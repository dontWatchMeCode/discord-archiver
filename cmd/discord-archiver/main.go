package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/dontWatchMeCode/discord-archiver/internal/api"
	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
	"github.com/dontWatchMeCode/discord-archiver/internal/certs"
	"github.com/dontWatchMeCode/discord-archiver/internal/ingest"
	"github.com/dontWatchMeCode/discord-archiver/internal/media"
	"github.com/dontWatchMeCode/discord-archiver/internal/proxy"
)

type proxyRuntime struct {
	ca        *certs.CA
	store     *archive.Archive
	processor *ingest.Processor
}

type mediaOptions struct {
	mediaDir     *string
	delayMs      *int
	retries      *int
	intervalSec  *int
	userAgent    *string
	skipPreviews *bool
	skipIcons    *bool
	skipAvatars  *bool
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <command> [options]\n\nCommands:\n  proxy    Run MITM proxy\n  media    Download attachments\n  serve    Run proxy + media watcher + archive API\n  api      Run archive HTTP API\n  swagger  Generate OpenAPI/Swagger JSON\n", os.Args[0])
		os.Exit(1)
	}

	cmd := os.Args[1]
	switch cmd {
	case "proxy":
		runProxy(os.Args[2:])
	case "media":
		runMedia(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	case "api":
		runAPI(os.Args[2:])
	case "swagger":
		runSwagger(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", os.Args[1])
		os.Exit(1)
	}
}

func runSwagger(args []string) {
	fs := flag.NewFlagSet("swagger", flag.ExitOnError)
	output := fs.String("output", "openapi.json", "output path for generated OpenAPI JSON")
	fs.Parse(args)

	spec, err := json.MarshalIndent(api.OpenAPISpec(), "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "generate swagger: %v\n", err)
		os.Exit(1)
	}

	if dir := filepath.Dir(*output); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "create output directory: %v\n", err)
			os.Exit(1)
		}
	}

	if err := os.WriteFile(*output, append(spec, '\n'), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write swagger file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("wrote OpenAPI spec to %s\n", *output)
}

func defaultDBPath() string {
	return defaultDataPath("archive.db")
}

func defaultMediaPath() string {
	return defaultDataPath("media")
}

func defaultDataPath(name string) string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return name
	}
	return filepath.Join(homeDir, ".local", "share", "discord-archiver", name)
}

func newLogger(debug bool) *slog.Logger {
	logLevel := slog.LevelInfo
	if debug {
		logLevel = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel}))
}

func openArchiveOrExit(logger *slog.Logger, dbPath string) *archive.Archive {
	store, err := archive.Open(context.Background(), dbPath)
	if err != nil {
		logger.Error("open archive", "error", err)
		os.Exit(1)
	}
	return store
}

func loadCAOrExit(logger *slog.Logger, dbPath string) *certs.CA {
	ca, err := certs.LoadOrCreateForDB(dbPath)
	if err != nil {
		logger.Error("load mitm CA", "error", err)
		os.Exit(1)
	}
	if ca.Created {
		logger.Info("generated local MITM CA", "cert", ca.CertPath, "key", ca.KeyPath)
	} else {
		logger.Info("loaded local MITM CA", "cert", ca.CertPath, "key", ca.KeyPath)
	}
	return ca
}

func initProxyRuntime(logger *slog.Logger, dbPath string) *proxyRuntime {
	ca := loadCAOrExit(logger, dbPath)
	store := openArchiveOrExit(logger, dbPath)
	return &proxyRuntime{
		ca:        ca,
		store:     store,
		processor: ingest.NewProcessor(logger, ingest.NewService(store), 2, 2048),
	}
}

func (r *proxyRuntime) Close() {
	if r == nil {
		return
	}
	if r.processor != nil {
		r.processor.Close()
	}
	if r.store != nil {
		_ = r.store.Close()
	}
}

func addMediaFlags(fs *flag.FlagSet) mediaOptions {
	return mediaOptions{
		mediaDir:     fs.String("media", defaultMediaPath(), "media directory path"),
		delayMs:      fs.Int("delay", 100, "delay between downloads in milliseconds (0 for no delay)"),
		retries:      fs.Int("retries", 1, "number of retry attempts per download (0 for no retries)"),
		intervalSec:  fs.Int("interval", 10, "watch interval in seconds"),
		userAgent:    fs.String("user-agent", "", "custom user agent (empty for random browser UA)"),
		skipPreviews: fs.Bool("skip-previews", false, "skip link preview image downloads"),
		skipIcons:    fs.Bool("skip-icons", false, "skip guild icon downloads"),
		skipAvatars:  fs.Bool("skip-avatars", false, "skip user avatar downloads"),
	}
}

func newMediaFetcher(logger *slog.Logger, store *archive.Archive, opts mediaOptions) *media.Fetcher {
	return media.NewFetcher(logger, store.DB, *opts.mediaDir, *opts.delayMs, *opts.retries, *opts.userAgent)
}

func runProxy(args []string) {
	fs := flag.NewFlagSet("proxy", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "sqlite database path")
	listen := fs.String("listen", "127.0.0.1:8080", "proxy listen address")
	verbose := fs.Bool("verbose", false, "enable verbose proxy logging")
	debug := fs.Bool("debug", false, "enable debug logging for gateway frames")
	fs.Parse(args)

	logger := newLogger(*debug)
	runtime := initProxyRuntime(logger, *dbPath)
	defer runtime.Close()

	server := proxy.NewServer(*listen, logger, runtime.processor, *verbose, runtime.ca.Certificate)
	if err := server.ListenAndServe(); err != nil {
		logger.Error("proxy stopped", "error", err)
		os.Exit(1)
	}
}

func runMedia(args []string) {
	fs := flag.NewFlagSet("media", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "sqlite database path")
	mediaOpts := addMediaFlags(fs)
	recheck := fs.Bool("recheck", false, "recheck downloaded files (verify sha256)")
	forceAll := fs.Bool("all", false, "with -recheck: also recheck attachments missing sha256")
	watch := fs.Bool("watch", false, "continuously watch for new attachments")
	orphan := fs.Bool("orphan", false, "list files on disk not in database")
	gc := fs.Bool("gc", false, "delete orphaned files (files on disk not in database)")
	clearPreviews := fs.Bool("clear-previews", false, "clear cached link preview metadata and remove orphaned preview blobs")
	clearPreviewImages := fs.Bool("clear-preview-images", false, "clear cached link preview images from the database and remove orphaned blobs")
	fs.Parse(args)

	logger := newLogger(false)
	store := openArchiveOrExit(logger, *dbPath)
	defer store.Close()

	fetcher := newMediaFetcher(logger, store, mediaOpts)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if *orphan {
		stats, err := fetcher.FindOrphans(ctx)
		if err != nil {
			logger.Error("find orphans failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("total files: %d, orphans: %d\n", stats.TotalFiles, stats.OrphanCount)
		for _, path := range stats.Orphans {
			fmt.Println(path)
		}
		return
	}

	if *gc {
		removed, err := fetcher.RemoveOrphans(ctx)
		if err != nil {
			logger.Error("remove orphans failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("removed %d orphaned files\n", removed)
		return
	}

	if *clearPreviews {
		cleared, err := fetcher.ClearLinkPreviews(ctx)
		if err != nil {
			logger.Error("clear previews failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("cleared %d cached previews\n", cleared)
		return
	}

	if *clearPreviewImages {
		cleared, err := fetcher.ClearLinkPreviewImages(ctx)
		if err != nil {
			logger.Error("clear preview images failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("cleared %d cached preview images\n", cleared)
		return
	}

	if *watch {
		runWatch(ctx, logger, fetcher, time.Duration(*mediaOpts.intervalSec)*time.Second, !*mediaOpts.skipPreviews, !*mediaOpts.skipIcons, !*mediaOpts.skipAvatars)
		return
	}

	var stats media.FetchStats
	var err error
	if *recheck {
		stats, err = fetcher.Recheck(ctx, *forceAll)
		if err != nil {
			logger.Error("recheck failed", "error", err)
			os.Exit(1)
		}
	} else {
		stats, err = fetchAll(ctx, logger, fetcher, !*mediaOpts.skipPreviews, !*mediaOpts.skipIcons, !*mediaOpts.skipAvatars)
		if err != nil {
			logger.Error("fetch failed", "error", err)
			os.Exit(1)
		}
	}

	fmt.Printf("total: %d, downloaded: %d, skipped: %d, failed: %d\n",
		stats.Total, stats.Downloaded, stats.Skipped, stats.Failed)
}

func fetchAll(ctx context.Context, logger *slog.Logger, fetcher *media.Fetcher, includePreviews bool, includeIcons bool, includeAvatars bool) (media.FetchStats, error) {
	var total media.FetchStats

	stats, err := fetcher.FetchPending(ctx)
	if err != nil {
		return total, fmt.Errorf("fetch attachments: %w", err)
	}
	addFetchStats(&total, stats)

	if includePreviews {
		stats, err = fetcher.FetchLinkPreviewImages(ctx)
		if err != nil {
			logger.Warn("fetch link preview images failed", "error", err)
		} else {
			addFetchStats(&total, stats)
		}
	}

	if includeIcons {
		stats, err = fetcher.FetchGuildIcons(ctx)
		if err != nil {
			logger.Warn("fetch guild icons failed", "error", err)
		} else {
			addFetchStats(&total, stats)
		}
	}

	if includeAvatars {
		stats, err = fetcher.FetchUserAvatars(ctx)
		if err != nil {
			logger.Warn("fetch user avatars failed", "error", err)
		} else {
			addFetchStats(&total, stats)
		}
	}

	return total, nil
}

func addFetchStats(total *media.FetchStats, stats media.FetchStats) {
	total.Total += stats.Total
	total.Downloaded += stats.Downloaded
	total.Skipped += stats.Skipped
	total.Failed += stats.Failed
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "sqlite database path")
	mediaOpts := addMediaFlags(fs)
	listen := fs.String("listen", "127.0.0.1:8080", "proxy listen address")
	apiListen := fs.String("api-listen", "127.0.0.1:8888", "api listen address")
	verbose := fs.Bool("verbose", false, "enable verbose proxy logging")
	debug := fs.Bool("debug", false, "enable debug logging for gateway frames")
	fs.Parse(args)

	logger := newLogger(*debug)
	runtime := initProxyRuntime(logger, *dbPath)
	defer runtime.Close()

	proxyServer := proxy.NewServer(*listen, logger, runtime.processor, *verbose, runtime.ca.Certificate)
	apiServer := api.NewServer(*apiListen, logger, runtime.store, *mediaOpts.mediaDir)

	fetcher := newMediaFetcher(logger, runtime.store, mediaOpts)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	go func() {
		if err := proxyServer.ListenAndServe(); err != nil {
			logger.Error("proxy stopped", "error", err)
			cancel()
		}
	}()

	go func() {
		if err := apiServer.ListenAndServe(); err != nil {
			logger.Error("api stopped", "error", err)
			cancel()
		}
	}()

	logger.Info("starting media watcher", "interval", fmt.Sprintf("%ds", *mediaOpts.intervalSec))
	runWatch(ctx, logger, fetcher, time.Duration(*mediaOpts.intervalSec)*time.Second, !*mediaOpts.skipPreviews, !*mediaOpts.skipIcons, !*mediaOpts.skipAvatars)

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := proxyServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Warn("proxy shutdown failed", "error", err)
	}
	if err := apiServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Warn("api shutdown failed", "error", err)
	}
}

func runWatch(ctx context.Context, logger *slog.Logger, fetcher *media.Fetcher, interval time.Duration, includePreviews bool, includeIcons bool, includeAvatars bool) {
	for {
		stats, err := fetchAll(ctx, logger, fetcher, includePreviews, includeIcons, includeAvatars)
		if err != nil {
			logger.Error("fetch failed", "error", err)
		} else if stats.Total > 0 {
			logger.Info("fetch completed",
				"total", stats.Total,
				"downloaded", stats.Downloaded,
				"skipped", stats.Skipped,
				"failed", stats.Failed)
		}

		select {
		case <-ctx.Done():
			logger.Info("watch stopped")
			return
		case <-time.After(interval):
			continue
		}
	}
}

func runAPI(args []string) {
	fs := flag.NewFlagSet("api", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "sqlite database path")
	listen := fs.String("listen", "127.0.0.1:8888", "api listen address")
	mediaDir := fs.String("media", defaultMediaPath(), "media directory path")
	debug := fs.Bool("debug", false, "enable debug logging")
	fs.Parse(args)

	logger := newLogger(*debug)
	store := openArchiveOrExit(logger, *dbPath)
	defer store.Close()

	server := api.NewServer(*listen, logger, store, *mediaDir)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	go func() {
		<-ctx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Warn("api shutdown failed", "error", err)
		}
	}()

	if err := server.ListenAndServe(); err != nil {
		logger.Error("api stopped", "error", err)
		os.Exit(1)
	}
}
