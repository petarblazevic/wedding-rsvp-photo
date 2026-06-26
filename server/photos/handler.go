// Package photos implements the POST /api/photos endpoint.
//
// The handler authenticates the uploader via a Google ID token, gates on the
// pinned upload window, restricts to an image MIME allow-list, ensures the
// uploader's per-email Drive folder exists, and streams the raw request body
// directly into a Drive upload (no buffering, no multipart parsing).
package photos

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/petar/rsvp_wedding_page/server/auth"
)

// reqID returns the X-Cloud-Trace-Context value stashed by main.go's
// request-id middleware, or "" when the header is absent (e.g. local dev).
func reqID(c *gin.Context) string {
	if v, ok := c.Get("request_id"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// MaxPhotoBytes caps the size of a single photo upload at 50 MiB.
// Requests advertising a larger X-Size are rejected with 413 before the
// body is read; bodies that exceed the cap mid-stream are likewise
// terminated by http.MaxBytesReader and translated to 413.
const MaxPhotoBytes int64 = 50 << 20

// TokenVerifier verifies a Google ID token and returns the verified email.
// *auth.VerifyIDToken (via AuthFunc adapter) satisfies this in production.
type TokenVerifier interface {
	VerifyIDToken(ctx context.Context, audience, token string) (email string, err error)
}

// DriveUploader is the subset of the Drive client this handler needs.
// *drive.Client satisfies this in production.
type DriveUploader interface {
	EnsureFolder(ctx context.Context, email string) (folderID string, err error)
	Upload(ctx context.Context, folderID, filename, mime string, size int64, body io.Reader) (driveFileID string, err error)
}

// Deps bundles the handler's runtime dependencies.
type Deps struct {
	Tokens      TokenVerifier
	Drive       DriveUploader
	Audience    string
	UploadOpen  time.Time
	UploadClose time.Time
	// Now is injectable so tests can drive the window gate deterministically.
	// If nil, time.Now is used.
	Now func() time.Time
}

// AuthFunc adapts a package-level function (e.g. auth.VerifyIDToken) to the
// TokenVerifier interface.
type AuthFunc func(ctx context.Context, audience, token string) (string, error)

// VerifyIDToken implements TokenVerifier.
func (f AuthFunc) VerifyIDToken(ctx context.Context, audience, token string) (string, error) {
	return f(ctx, audience, token)
}

// Register wires POST /api/photos onto r.
func Register(r gin.IRouter, deps Deps) {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	r.POST("/api/photos", func(c *gin.Context) {
		handle(c, deps)
	})
}

// allowedMIMEs is the case-insensitive allow-list of image content types.
var allowedMIMEs = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/heic": true,
	"image/heif": true,
	"image/webp": true,
}

func handle(c *gin.Context, deps Deps) {
	// C2: bearer parse first — cheap, no network. But window gate comes
	// before token verification (C3) since that may hit the network.
	authz := c.GetHeader("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(authz, prefix) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "auth"})
		return
	}
	token := strings.TrimSpace(authz[len(prefix):])
	if token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "auth"})
		return
	}

	// C3: window gate before any network call.
	now := deps.Now()
	if now.Before(deps.UploadOpen) || now.After(deps.UploadClose) {
		c.JSON(http.StatusForbidden, gin.H{"error": "upload_closed"})
		return
	}

	// C4: MIME allow-list.
	rawCT := c.GetHeader("Content-Type")
	mediaType, _, err := mime.ParseMediaType(rawCT)
	if err != nil {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "unsupported_type"})
		return
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if !allowedMIMEs[mediaType] {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "unsupported_type"})
		return
	}

	// C5: verify token.
	email, err := deps.Tokens.VerifyIDToken(c.Request.Context(), deps.Audience, token)
	if err != nil {
		// FC3: classify the failure into a small reason set rather than
		// logging the raw error, which can contain Google's response body or
		// other claim material. The handler still 401s indistinguishably.
		reason := "invalid"
		if errors.Is(err, auth.ErrUnverified) {
			reason = "unverified_email"
		}
		slog.Warn("photos: token verify failed", "reason", reason, "request_id", reqID(c))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "auth"})
		return
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "auth"})
		return
	}

	// C6: filename + size headers.
	filename := sanitizeFilename(c.GetHeader("X-Filename"))
	size, _ := strconv.ParseInt(c.GetHeader("X-Size"), 10, 64)

	// FA1: reject oversized uploads early based on declared X-Size.
	if size > MaxPhotoBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "too_large"})
		return
	}
	// FA1: cap the actual body length too; clients can lie about X-Size
	// (or omit it). MaxBytesReader returns *http.MaxBytesError on overflow,
	// which we translate to 413 below.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxPhotoBytes)

	folderID, err := deps.Drive.EnsureFolder(c.Request.Context(), email)
	if err != nil {
		slog.Error("photos: ensure folder", "err", err, "email", email, "request_id", reqID(c))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal"})
		return
	}

	driveFileID, err := deps.Drive.Upload(c.Request.Context(), folderID, filename, mediaType, size, c.Request.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "too_large"})
			return
		}
		slog.Error("photos: upload", "err", err, "email", email, "filename", filename, "request_id", reqID(c))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"driveFileId": driveFileID,
		"name":        filename,
	})
}

// sanitizeFilename strips path separators and control characters from the
// X-Filename header, falling back to "photo.jpg" if the result is empty.
// The output is capped at 200 chars.
func sanitizeFilename(in string) string {
	in = strings.TrimSpace(in)
	var b strings.Builder
	b.Grow(len(in))
	for _, r := range in {
		switch {
		case r == '/' || r == '\\':
			// drop path separators
		case r < 0x20 || r == 0x7f:
			// drop ASCII control chars (including NUL, newlines, DEL)
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "photo.jpg"
	}
	// FC3: truncate at 200 runes (UTF-8 safe), not 200 bytes. Slicing a byte
	// boundary mid-rune produces invalid UTF-8 that Drive will round-trip
	// as replacement characters.
	if utf8.RuneCountInString(out) > 200 {
		r := []rune(out)
		out = string(r[:200])
	}
	return out
}
