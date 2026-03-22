package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
)

func newHumaAPI(mux *http.ServeMux) huma.API {
	config := huma.DefaultConfig("Discord Archiver API", "0.1.0")
	config.Info.Description = "HTTP API for querying a local Discord archive database."
	config.OpenAPIPath = "/api/openapi"
	config.DocsPath = ""
	return humago.New(mux, config)
}

func registerRoutes(api huma.API, logger *slog.Logger, store *archive.Archive) {
	service := &service{
		logger: logger,
		store:  store,
		previewClient: &http.Client{
			Timeout: 4 * time.Second,
		},
		previewFetchQueue: make(chan string, 128),
		previewFetchSet:   make(map[string]struct{}),
	}
	service.startPreviewFetchWorker()

	huma.Register(api, huma.Operation{
		OperationID: "health",
		Method:      http.MethodGet,
		Path:        "/api/healthz",
		Summary:     "Check API health",
		Tags:        []string{"Meta"},
	}, service.health)

	huma.Register(api, huma.Operation{
		OperationID: "get-stats",
		Method:      http.MethodGet,
		Path:        "/api/stats",
		Summary:     "Get archive statistics",
		Tags:        []string{"Meta"},
	}, service.stats)

	huma.Register(api, huma.Operation{
		OperationID: "get-current-user",
		Method:      http.MethodGet,
		Path:        "/api/users/@me",
		Summary:     "Get the archived current user",
		Errors:      []int{http.StatusNotFound},
		Tags:        []string{"Meta"},
	}, service.getCurrentUser)

	huma.Register(api, huma.Operation{
		OperationID: "list-guilds",
		Method:      http.MethodGet,
		Path:        "/api/guilds",
		Summary:     "List archived guilds",
		Description: "Returns guild navigation data sourced from the archive database.",
		Tags:        []string{"Guilds"},
	}, service.listGuilds)

	huma.Register(api, huma.Operation{
		OperationID: "list-channels",
		Method:      http.MethodGet,
		Path:        "/api/channels",
		Summary:     "List archived channels",
		Description: "Returns archived channels, optionally filtered to a single guild.",
		Tags:        []string{"Channels"},
	}, service.listChannels)

	huma.Register(api, huma.Operation{
		OperationID: "list-channel-messages",
		Method:      http.MethodGet,
		Path:        "/api/channels/{channel_id}/messages",
		Summary:     "List latest message snapshots for a channel",
		Description: "Returns paginated message history using the latest stored version for each message.",
		Tags:        []string{"Messages"},
	}, service.listMessages)

	huma.Register(api, huma.Operation{
		OperationID: "list-channel-recipients",
		Method:      http.MethodGet,
		Path:        "/api/channels/{channel_id}/recipients",
		Summary:     "List archived DM recipients for a channel",
		Description: "Returns known channel recipients when the archive captured DM recipient metadata.",
		Tags:        []string{"Channels"},
	}, service.listChannelRecipients)

	huma.Register(api, huma.Operation{
		OperationID: "search-messages",
		Method:      http.MethodGet,
		Path:        "/api/messages/search",
		Summary:     "Search latest message content across the archive",
		Description: "Searches the latest stored content for each archived message with optional guild, channel, date, and cursor filters.",
		Errors:      []int{http.StatusBadRequest},
		Tags:        []string{"Messages"},
	}, service.searchMessages)

	huma.Register(api, huma.Operation{
		OperationID: "list-media",
		Method:      http.MethodGet,
		Path:        "/api/media",
		Summary:     "List archived media attachments",
		Description: "Returns paginated image, video, and audio attachments across the archive without search.",
		Errors:      []int{http.StatusBadRequest},
		Tags:        []string{"Messages"},
	}, service.listMedia)

	huma.Register(api, huma.Operation{
		OperationID: "get-message",
		Method:      http.MethodGet,
		Path:        "/api/messages/{message_id}",
		Summary:     "Get a single message with context",
		Description: "Returns one message with its latest content snapshot, attachments, author, channel, and guild context.",
		Errors:      []int{http.StatusNotFound},
		Tags:        []string{"Messages"},
	}, service.getMessage)
}

func OpenAPISpec() *huma.OpenAPI {
	mux := http.NewServeMux()
	api := newHumaAPI(mux)
	registerRoutes(api, nil, nil)
	return api.OpenAPI()
}
