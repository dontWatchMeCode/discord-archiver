package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/elazarl/goproxy"

	"github.com/Roachbones/discordless/discordless-go/internal/gateway"
	"github.com/Roachbones/discordless/discordless-go/internal/ingest"
)

type Server struct {
	proxy  *goproxy.ProxyHttpServer
	logger *slog.Logger
	listen string
}

func NewServer(listen string, logger *slog.Logger, ingester *ingest.Service, verbose bool, ca tls.Certificate) *Server {
	proxyServer := goproxy.NewProxyHttpServer()
	proxyServer.Verbose = verbose
	proxyServer.OnRequest().HandleConnectFunc(func(host string, ctx *goproxy.ProxyCtx) (*goproxy.ConnectAction, string) {
		return &goproxy.ConnectAction{
			Action:    goproxy.ConnectMitm,
			TLSConfig: goproxy.TLSConfigFromCA(&ca),
		}, host
	})
	proxyServer.OnResponse().DoFunc(func(resp *http.Response, ctx *goproxy.ProxyCtx) *http.Response {
		if resp == nil || resp.Request == nil || resp.Body == nil {
			return resp
		}

		if isDiscordGatewayHandshake(resp.Request) && isWebSocketUpgrade(resp) {
			logger.Info("saw discord gateway handshake", "url", resp.Request.URL.String())
			stream := gateway.NewStream(logger, ingester, resp.Request.URL.String())
			origBody := resp.Body
			readWriter, ok := origBody.(io.ReadWriter)
			if !ok {
				logger.Warn("gateway body is not read-writable", "url", resp.Request.URL.String())
				return resp
			}
			resp.Body = &gateway.TapReadWriter{
				Inner: readWriter,
				CloseFunc: func() error {
					return origBody.Close()
				},
				OnRead: func(p []byte) error {
					if err := stream.WriteServerBytes(context.Background(), p, time.Now().UTC()); err != nil {
						logger.Warn("gateway capture error", "error", err, "url", resp.Request.URL.String())
					}
					return nil
				},
			}
			return resp
		}

		if !isDiscordJSONResponse(resp.Request) {
			return resp
		}

		logger.Info("saw discord rest response", "url", resp.Request.URL.String())

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			logger.Error("read response body", "error", err, "url", resp.Request.URL.String())
			return resp
		}

		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
		resp.ContentLength = int64(len(body))

		contentType := resp.Header.Get("Content-Type")
		if !strings.Contains(contentType, "application/json") {
			return resp
		}

		if isGuildMetadataURL(resp.Request.URL) {
			logger.Info("guild metadata response body", "url", resp.Request.URL.String(), "body_preview", previewBody(body, 400))
		}

		kind, count, err := ingester.IngestRESTResponse(context.Background(), resp.Request.URL.String(), body, time.Now().UTC())
		if err != nil {
			logger.Error("ingest discord response", "error", err, "url", resp.Request.URL.String())
			return resp
		}

		if count > 0 {
			logger.Info("archived discord data", "kind", kind, "count", count, "url", resp.Request.URL.String())
		}

		return resp
	})

	return &Server{
		proxy:  proxyServer,
		logger: logger,
		listen: listen,
	}
}

func (s *Server) ListenAndServe() error {
	s.logger.Info("starting proxy", "listen", s.listen)
	return http.ListenAndServe(s.listen, s.proxy)
}

func isDiscordJSONResponse(req *http.Request) bool {
	if req == nil || req.URL == nil {
		return false
	}
	if !strings.EqualFold(req.Method, http.MethodGet) {
		return false
	}
	if !isDiscordHost(req.URL.Hostname()) {
		return false
	}
	path := req.URL.Path
	return strings.HasPrefix(path, "/api/v")
}

func isDiscordGatewayHandshake(req *http.Request) bool {
	if req == nil || req.URL == nil {
		return false
	}
	if !strings.EqualFold(req.Method, http.MethodGet) {
		return false
	}
	host := strings.ToLower(req.URL.Hostname())
	return strings.Contains(host, "gateway") && isDiscordHost(host)
}

func isWebSocketUpgrade(resp *http.Response) bool {
	if resp == nil {
		return false
	}
	return resp.StatusCode == http.StatusSwitchingProtocols && strings.Contains(strings.ToLower(resp.Header.Get("Upgrade")), "websocket")
}

func isDiscordHost(host string) bool {
	host = strings.ToLower(host)
	for _, suffix := range []string{"discord.com", "discord.gg", "discord.net", "discordapp.com", "discordapp.net"} {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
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
