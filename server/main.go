// Command server is the Wedding RSVP backend. It exposes:
//   - POST /api/rsvp  (Track B)
//   - POST /api/photos (Track C, mounted later)
//   - GET  /healthz
//
// Configuration is read from the environment (see config.go). The single
// binary is intended to run on Cloud Run.
package main

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"github.com/petar/rsvp_wedding_page/server/auth"
	"github.com/petar/rsvp_wedding_page/server/drive"
	"github.com/petar/rsvp_wedding_page/server/photos"
	"github.com/petar/rsvp_wedding_page/server/rsvp"
	"github.com/petar/rsvp_wedding_page/server/sheets"
	"github.com/petar/rsvp_wedding_page/server/staticfs"
)

func main() {
	cfg, err := Load()
	if err != nil {
		slog.Error("config load failed", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()

	sheetsClient, err := sheets.NewClient(ctx, []byte(cfg.CredentialsJSON), cfg.SheetID)
	if err != nil {
		slog.Error("sheets client init failed", "err", err)
		os.Exit(1)
	}

	driveClient, err := drive.NewClient(ctx, []byte(cfg.CredentialsJSON), cfg.DriveParentFolderID)
	if err != nil {
		slog.Error("drive client init failed", "err", err)
		os.Exit(1)
	}

	if os.Getenv("GIN_MODE") != "debug" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	// FC1: Cloud Run terminates TLS at the load balancer and the real client
	// IP is on the connection's RemoteAddr. Nil trusted proxies tells gin to
	// trust RemoteAddr directly rather than honouring forwarded headers.
	_ = r.SetTrustedProxies(nil)
	r.Use(gin.Logger(), gin.Recovery())

	// FC1: capture Cloud Run's request id so handler-level slog lines can
	// stitch into the access log. Header looks like
	// "TRACE_ID/SPAN_ID;o=TRACE_TRUE"; we store the raw value verbatim.
	r.Use(func(c *gin.Context) {
		trace := c.GetHeader("X-Cloud-Trace-Context")
		if trace != "" {
			c.Set("request_id", trace)
		}
		c.Next()
	})

	corsCfg := cors.Config{
		AllowMethods:     []string{"POST", "OPTIONS", "GET"},
		AllowHeaders:     []string{"Content-Type", "Authorization", "X-Filename", "X-Last-Modified", "X-Size"},
		AllowCredentials: false,
	}
	if cfg.AllowedOrigin == "*" {
		corsCfg.AllowAllOrigins = true
		slog.Warn(`CORS: ALLOWED_ORIGIN="*" — browsers will refuse to send Authorization on photo uploads. Set a concrete origin for production.`)
	} else {
		corsCfg.AllowOrigins = []string{cfg.AllowedOrigin}
	}
	r.Use(cors.New(corsCfg))

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// === route registration ===
	rsvpDeps := rsvp.Deps{Sheets: sheetsClient, Deadline: cfg.RSVPDeadline, IPHashSalt: cfg.IPHashSalt, Zone: cfg.Zone}
	rsvp.Register(r, rsvpDeps)
	photosDeps := photos.Deps{
		Tokens:      photos.AuthFunc(auth.VerifyIDToken),
		Drive:       driveClient,
		Audience:    cfg.OAuthAudience,
		UploadOpen:  cfg.UploadOpen,
		UploadClose: cfg.UploadClose,
	}
	photos.Register(r, photosDeps)
	// ===========================

	// Serve the embedded SPA for any non-API route. /api/* and /healthz are
	// already registered above; NoRoute fires for everything else, including
	// deep links that should render the client-side root.
	spaFS := staticfs.FS()
	r.NoRoute(func(c *gin.Context) {
		// FA4: smoke invariants — GET /embed.go, /../etc/passwd,
		// /assets/missing.css → all 404 or index.html, never source files
		// outside dist/. Source files are no longer in the embedded FS
		// (FA3 moved them to staticfs/), and this whitelist is the
		// belt-and-braces guard.
		path := strings.TrimPrefix(c.Request.URL.Path, "/")
		if path == "" {
			http.ServeFileFS(c.Writer, c.Request, spaFS, "index.html")
			return
		}
		if !fs.ValidPath(path) {
			// Malformed paths (e.g. containing ".." or empty segments)
			// can't be SPA routes either; reject outright rather than
			// papering over with index.html.
			c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
			return
		}
		// Only index.html itself and files under assets/ are real static
		// resources. Everything else is a deep-link to the SPA router; we
		// serve index.html without ever touching the filesystem for the
		// requested path.
		if path != "index.html" && !strings.HasPrefix(path, "assets/") {
			http.ServeFileFS(c.Writer, c.Request, spaFS, "index.html")
			return
		}
		if f, err := spaFS.Open(path); err == nil {
			_ = f.Close()
			http.ServeFileFS(c.Writer, c.Request, spaFS, path)
			return
		}
		// A missing asset (e.g. /assets/old-hash.css) returns 404 rather
		// than silently serving index.html with the wrong Content-Type.
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
	})

	addr := ":" + cfg.Port
	slog.Info("server listening", "addr", addr)
	// Cloud Run is deployed with --use-http2, so it forwards HTTP/2 cleartext
	// (h2c) to the container. Wrap the gin handler in an h2c handler so the
	// server accepts both HTTP/1.1 and h2c — without this, Cloud Run resets
	// every request with "upstream ... protocol error". h2c also lets photo
	// uploads stream past Cloud Run's 32 MiB HTTP/1 request limit (cap: 50 MiB).
	srv := &http.Server{Addr: addr, Handler: h2c.NewHandler(r, &http2.Server{})}
	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server exited", "err", err)
		os.Exit(1)
	}
}
