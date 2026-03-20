package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/elazarl/goproxy"

	"github.com/dontWatchMeCode/discord-archiver/internal/discord"
	"github.com/dontWatchMeCode/discord-archiver/internal/gateway"
	"github.com/dontWatchMeCode/discord-archiver/internal/ingest"
)

type Server struct {
	proxy      *goproxy.ProxyHttpServer
	logger     *slog.Logger
	listen     string
	httpServer *http.Server
}

func NewServer(listen string, logger *slog.Logger, processor *ingest.Processor, verbose bool, ca tls.Certificate) *Server {
	proxyServer := goproxy.NewProxyHttpServer()
	proxyServer.Verbose = verbose
	proxyServer.OnRequest().DoFunc(func(req *http.Request, ctx *goproxy.ProxyCtx) (*http.Request, *http.Response) {
		if req == nil || req.URL == nil {
			return req, nil
		}
		if discord.IsKnownHost(req.URL.Hostname()) {
			return req, nil
		}
		logger.Warn("rejecting non-discord proxy request", "host", req.URL.Hostname(), "method", req.Method)
		return req, goproxy.NewResponse(req, goproxy.ContentTypeText, http.StatusForbidden, "proxy only allows Discord hosts")
	})
	proxyServer.OnRequest().HandleConnectFunc(func(host string, ctx *goproxy.ProxyCtx) (*goproxy.ConnectAction, string) {
		if !discord.IsKnownHost(connectHostname(host)) {
			logger.Warn("rejecting non-discord CONNECT", "host", host)
			return goproxy.RejectConnect, host
		}
		return &goproxy.ConnectAction{
			Action:    goproxy.ConnectMitm,
			TLSConfig: goproxy.TLSConfigFromCA(&ca),
		}, host
	})
	proxyServer.OnResponse().DoFunc(func(resp *http.Response, ctx *goproxy.ProxyCtx) *http.Response {
		if resp == nil || resp.Request == nil || resp.Body == nil {
			return resp
		}

		if handleGatewayHandshakeResponse(resp, logger, processor) {
			return resp
		}

		handleDiscordRESTResponse(resp, logger, processor)
		return resp
	})

	return &Server{
		proxy:  proxyServer,
		logger: logger,
		listen: listen,
	}
}

func handleGatewayHandshakeResponse(resp *http.Response, logger *slog.Logger, processor *ingest.Processor) bool {
	if !isDiscordGatewayHandshake(resp.Request) || !isWebSocketUpgrade(resp) {
		return false
	}

	logger.Info("saw discord gateway handshake", "url", resp.Request.URL.String())
	stream := gateway.NewStream(logger, processor, resp.Request.URL.String())
	origBody := resp.Body
	readWriter, ok := origBody.(io.ReadWriter)
	if !ok {
		logger.Warn("gateway body is not read-writable", "url", resp.Request.URL.String())
		return true
	}

	// After a successful websocket upgrade, goproxy keeps using resp.Body as the
	// bidirectional tunnel. Wrapping that stream lets us inspect server frames
	// without changing how the upgraded connection behaves.
	resp.Body = &gateway.TapReadWriter{
		Inner: readWriter,
		CloseFunc: func() error {
			return origBody.Close()
		},
		OnRead: func(p []byte) error {
			if err := stream.WriteServerBytes(p, time.Now().UTC()); err != nil {
				logger.Warn("gateway capture error", "error", err, "url", resp.Request.URL.String())
			}
			return nil
		},
	}
	return true
}

func handleDiscordRESTResponse(resp *http.Response, logger *slog.Logger, processor *ingest.Processor) {
	if !isDiscordJSONResponse(resp.Request) {
		return
	}

	logger.Info("saw discord rest response", "url", resp.Request.URL.String())

	body, err := readAndRestoreResponseBody(resp)
	if err != nil {
		logger.Error("read response body", "error", err, "url", resp.Request.URL.String())
		return
	}

	if !isJSONContentType(resp.Header.Get("Content-Type")) {
		return
	}

	if isGuildMetadataURL(resp.Request.URL) {
		logger.Info("guild metadata response body", "url", resp.Request.URL.String(), "body_preview", previewBody(body, 400))
	}

	processor.EnqueueREST(resp.Request.URL.String(), body, time.Now().UTC())
}

func readAndRestoreResponseBody(resp *http.Response) ([]byte, error) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(body))
	resp.ContentLength = int64(len(body))
	return body, nil
}

func (s *Server) ListenAndServe() error {
	s.logger.Info("starting proxy", "listen", s.listen)
	s.httpServer = &http.Server{Addr: s.listen, Handler: s.proxy}
	err := s.httpServer.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s == nil || s.httpServer == nil {
		return nil
	}
	return s.httpServer.Shutdown(ctx)
}

func isDiscordJSONResponse(req *http.Request) bool {
	if !isDiscordGET(req) {
		return false
	}
	return strings.HasPrefix(req.URL.Path, "/api/v")
}

func connectHostname(hostport string) string {
	if hostport == "" {
		return ""
	}
	parsedHost := hostport
	if strings.Contains(hostport, "://") {
		if parsed, err := url.Parse(hostport); err == nil {
			parsedHost = parsed.Host
		}
	}
	hostname, _, err := net.SplitHostPort(parsedHost)
	if err == nil {
		return hostname
	}
	if addrErr, ok := err.(*net.AddrError); ok && strings.Contains(addrErr.Err, "missing port in address") {
		return parsedHost
	}
	return parsedHost
}

func isDiscordGatewayHandshake(req *http.Request) bool {
	if !isDiscordGET(req) {
		return false
	}
	host := strings.ToLower(req.URL.Hostname())
	return strings.Contains(host, "gateway")
}

func isDiscordGET(req *http.Request) bool {
	if req == nil || req.URL == nil {
		return false
	}
	if !strings.EqualFold(req.Method, http.MethodGet) {
		return false
	}
	return discord.IsKnownHost(req.URL.Hostname())
}

func isWebSocketUpgrade(resp *http.Response) bool {
	if resp == nil {
		return false
	}
	return resp.StatusCode == http.StatusSwitchingProtocols && strings.Contains(strings.ToLower(resp.Header.Get("Upgrade")), "websocket")
}

func isGuildMetadataURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	path := u.Path
	return strings.Contains(path, "/guilds/") || strings.HasSuffix(path, "/users/@me/guilds")
}

func previewBody(body []byte, max int) string {
	text := string(body)
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.ReplaceAll(text, "\r", " ")
	if len(text) > max {
		return text[:max]
	}
	return text
}

func isJSONContentType(contentType string) bool {
	return strings.Contains(contentType, "application/json")
}
