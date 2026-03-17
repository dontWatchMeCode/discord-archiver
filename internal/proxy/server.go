package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/elazarl/goproxy"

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

		if !isDiscordMessagesResponse(resp.Request) {
			return resp
		}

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

		count, err := ingester.IngestRESTMessages(context.Background(), resp.Request.URL.String(), body, time.Now().UTC())
		if err != nil {
			logger.Error("ingest messages", "error", err, "url", resp.Request.URL.String())
			return resp
		}

		if count > 0 {
			logger.Info("archived messages", "count", count, "url", resp.Request.URL.String())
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

func isDiscordMessagesResponse(req *http.Request) bool {
	if req == nil || req.URL == nil {
		return false
	}
	if !strings.EqualFold(req.Method, http.MethodGet) {
		return false
	}
	host := strings.ToLower(req.URL.Hostname())
	if host != "discord.com" && host != "www.discord.com" {
		return false
	}
	path := req.URL.Path
	return strings.HasPrefix(path, "/api/v") && strings.Contains(path, "/channels/") && strings.HasSuffix(path, "/messages")
}
