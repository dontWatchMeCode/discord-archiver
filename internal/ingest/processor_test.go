package ingest

import (
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestProcessorEnqueueAfterCloseDoesNotPanic(t *testing.T) {
	t.Parallel()

	processor := NewProcessor(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, 1, 1)
	processor.Close()

	processor.EnqueueREST("https://discord.com/api/v9/channels/1/messages", []byte(`[]`), time.Now().UTC())
	processor.EnqueueGatewayPayload([]byte(`{"t":"READY","d":{}}`), time.Now().UTC())
}
