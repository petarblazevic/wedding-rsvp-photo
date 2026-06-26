// Package rsvp implements the POST /api/rsvp endpoint.
//
// The handler validates the JSON payload per CONTRACTS.md, gates on the
// pinned RSVP deadline, computes a salted sha256 hash of the client IP, and
// appends the row to a SheetAppender. The SheetAppender interface lets us
// fake the Sheets client in tests without touching the network.
package rsvp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/petar/rsvp_wedding_page/server/sheets"
)

// SheetAppender is the single dependency the handler needs from the Sheets
// client. *sheets.Client satisfies this interface in production.
type SheetAppender interface {
	AppendRSVP(ctx context.Context, row sheets.RSVPRow) error
}

// Deps bundles the handler's runtime dependencies. Now is injectable so
// tests can drive the deadline gate deterministically; if nil, time.Now is
// used.
type Deps struct {
	Sheets     SheetAppender
	Deadline   time.Time
	IPHashSalt string
	Now        func() time.Time
	// Zone is the project time zone (Europe/Zagreb in production). The
	// handler converts `Now()` into this zone before stamping the Sheet row
	// so timestamps carry the right offset (`+02:00`). If nil, time.UTC is
	// used as a defensive fallback.
	Zone *time.Location
}

// Register mounts POST /api/rsvp on the given router.
func Register(r gin.IRouter, deps Deps) {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Zone == nil {
		deps.Zone = time.UTC
	}
	r.POST("/api/rsvp", handle(deps))
}

// Defensive cap on additional guests so a malicious client can't OOM us
// with a giant array. Real weddings won't come close.
const maxAdditionalGuests = 50

// Field length cap shared by name and each additional-guest entry.
const maxNameLen = 120

type request struct {
	Name             string   `json:"name"`
	Attending        bool     `json:"attending"`
	AdditionalGuests []string `json:"additionalGuests"`
	SubmittedAt      string   `json:"submittedAt"`
}

// reqID returns the X-Cloud-Trace-Context value stashed by main.go's
// request-id middleware, or "" when absent.
func reqID(c *gin.Context) string {
	if v, ok := c.Get("request_id"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func handle(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req request
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "validation"})
			return
		}

		name := strings.TrimSpace(req.Name)
		if name == "" || len([]rune(name)) > maxNameLen {
			c.JSON(http.StatusBadRequest, gin.H{"error": "validation"})
			return
		}

		// FC4: enforce the CONTRACTS.md shape for submittedAt — must parse as
		// RFC3339 if present. The value is still semantically ignored (the
		// server stamps its own Now()) but we reject junk so clients can't
		// silently drift from the contract.
		if req.SubmittedAt != "" {
			if _, err := time.Parse(time.RFC3339, req.SubmittedAt); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "validation"})
				return
			}
		}

		if len(req.AdditionalGuests) > maxAdditionalGuests {
			c.JSON(http.StatusBadRequest, gin.H{"error": "validation"})
			return
		}

		// Trim each guest; drop empties; reject any non-empty entry that
		// exceeds the length cap.
		cleaned := make([]string, 0, len(req.AdditionalGuests))
		for _, g := range req.AdditionalGuests {
			g = strings.TrimSpace(g)
			if g == "" {
				continue
			}
			if len([]rune(g)) > maxNameLen {
				c.JSON(http.StatusBadRequest, gin.H{"error": "validation"})
				return
			}
			cleaned = append(cleaned, g)
		}

		now := deps.Now().In(deps.Zone)
		if now.After(deps.Deadline) {
			c.JSON(http.StatusForbidden, gin.H{"error": "deadline_passed"})
			return
		}

		sum := sha256.Sum256([]byte(c.ClientIP() + deps.IPHashSalt))
		ipHash := hex.EncodeToString(sum[:])

		row := sheets.RSVPRow{
			Timestamp:           now,
			Name:                name,
			Attending:           req.Attending,
			AdditionalGuestsCSV: strings.Join(cleaned, ", "),
			SourceIPHash:        ipHash,
		}

		if err := deps.Sheets.AppendRSVP(c.Request.Context(), row); err != nil {
			slog.Error("rsvp: append failed", "err", err, "request_id", reqID(c))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}
