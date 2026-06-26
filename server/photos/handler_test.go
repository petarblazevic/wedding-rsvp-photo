package photos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/petar/rsvp_wedding_page/server/auth"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// --- fakes ----------------------------------------------------------------

type fakeAuth struct {
	email string
	err   error

	calls    int
	gotAud   string
	gotToken string
}

func (f *fakeAuth) VerifyIDToken(_ context.Context, audience, token string) (string, error) {
	f.calls++
	f.gotAud = audience
	f.gotToken = token
	if f.err != nil {
		return "", f.err
	}
	return f.email, nil
}

type fakeDrive struct {
	folderID         string
	ensureErr        error
	uploadErr        error
	uploadDriveID    string
	drainOnUpload    bool

	ensureCalls   int
	ensureEmail   string

	uploadCalls    int
	gotFolderID    string
	gotFilename    string
	gotMime        string
	gotSize        int64
	bytesRead      int64
	gotBodyIsBuf   bool
}

func (f *fakeDrive) EnsureFolder(_ context.Context, email string) (string, error) {
	f.ensureCalls++
	f.ensureEmail = email
	if f.ensureErr != nil {
		return "", f.ensureErr
	}
	if f.folderID == "" {
		return "dest-folder", nil
	}
	return f.folderID, nil
}

func (f *fakeDrive) Upload(_ context.Context, folderID, filename, mimeType string, size int64, body io.Reader) (string, error) {
	f.uploadCalls++
	f.gotFolderID = folderID
	f.gotFilename = filename
	f.gotMime = mimeType
	f.gotSize = size
	// Streaming assertion: the body passed in should NOT be a *bytes.Buffer.
	// Gin's c.Request.Body is an io.ReadCloser wrapping the test request body.
	if _, ok := body.(*bytes.Buffer); ok {
		f.gotBodyIsBuf = true
	}
	if f.uploadErr != nil {
		return "", f.uploadErr
	}
	if f.drainOnUpload {
		n, err := io.Copy(io.Discard, body)
		f.bytesRead = n
		if err != nil {
			// Propagate so the handler can translate *http.MaxBytesError → 413.
			return "", err
		}
	}
	if f.uploadDriveID == "" {
		return "drive-file-id", nil
	}
	return f.uploadDriveID, nil
}

// countingReader counts bytes pulled through it.
type countingReader struct {
	src io.Reader
	n   int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.src.Read(p)
	c.n += int64(n)
	return n, err
}

// --- harness --------------------------------------------------------------

type setup struct {
	deps   Deps
	auth   *fakeAuth
	drive  *fakeDrive
	router *gin.Engine
}

func newSetup(t *testing.T, opts ...func(*setup)) *setup {
	t.Helper()
	s := &setup{
		auth:  &fakeAuth{email: "Alice@Example.COM"},
		drive: &fakeDrive{drainOnUpload: true},
	}
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, time.UTC)
	s.deps = Deps{
		Tokens:      s.auth,
		Drive:       s.drive,
		Audience:    "test-audience",
		UploadOpen:  time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC),
		UploadClose: time.Date(2026, 9, 6, 23, 59, 59, 0, time.UTC),
		Now:         func() time.Time { return now },
	}
	for _, opt := range opts {
		opt(s)
	}
	r := gin.New()
	Register(r, s.deps)
	s.router = r
	return s
}

func (s *setup) do(method, path string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.router.ServeHTTP(w, req)
	return w
}

func defaultHeaders(extra map[string]string) map[string]string {
	h := map[string]string{
		"Authorization": "Bearer test-token",
		"Content-Type":  "image/jpeg",
		"X-Filename":    "x.jpg",
	}
	for k, v := range extra {
		h[k] = v
	}
	return h
}

// --- tests ----------------------------------------------------------------

func TestHandler_HappyPath_1KB(t *testing.T) {
	s := newSetup(t)
	body := bytes.NewReader(make([]byte, 1024))
	w := s.do(http.MethodPost, "/api/photos", body,
		defaultHeaders(map[string]string{"X-Size": "1024"}))

	if w.Code != 200 {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("json: %v", err)
	}
	if resp["driveFileId"] != "drive-file-id" {
		t.Errorf("driveFileId = %q", resp["driveFileId"])
	}
	if resp["name"] != "x.jpg" {
		t.Errorf("name = %q", resp["name"])
	}
	if s.drive.gotFolderID != "dest-folder" {
		t.Errorf("folderID = %q", s.drive.gotFolderID)
	}
	if s.drive.gotFilename != "x.jpg" {
		t.Errorf("filename = %q", s.drive.gotFilename)
	}
	if s.drive.gotMime != "image/jpeg" {
		t.Errorf("mime = %q", s.drive.gotMime)
	}
	if s.drive.gotSize != 1024 {
		t.Errorf("size = %d", s.drive.gotSize)
	}
	if s.drive.bytesRead != 1024 {
		t.Errorf("bytes drained = %d, want 1024", s.drive.bytesRead)
	}
	if s.drive.gotBodyIsBuf {
		t.Errorf("upload body should not be a *bytes.Buffer (must stream)")
	}
	// Email lowercased before EnsureFolder
	if s.drive.ensureEmail != "alice@example.com" {
		t.Errorf("ensureEmail = %q, want lowercased", s.drive.ensureEmail)
	}
	if s.auth.gotAud != "test-audience" {
		t.Errorf("audience = %q", s.auth.gotAud)
	}
	if s.auth.gotToken != "test-token" {
		t.Errorf("token = %q", s.auth.gotToken)
	}
}

func TestHandler_HappyPath_12MiB(t *testing.T) {
	const size = 12 * 1024 * 1024
	s := newSetup(t)
	cr := &countingReader{src: bytes.NewReader(make([]byte, size))}
	// Wrap our counting reader into the request body via io.NopCloser-equiv:
	// httptest.NewRequest accepts an io.Reader and wraps it.
	w := s.do(http.MethodPost, "/api/photos", cr,
		defaultHeaders(map[string]string{"X-Size": strconv.Itoa(size)}))

	if w.Code != 200 {
		t.Fatalf("status = %d; body=%s", w.Code, w.Body.String())
	}
	if s.drive.bytesRead != int64(size) {
		t.Errorf("bytes drained = %d, want %d", s.drive.bytesRead, size)
	}
	if cr.n != int64(size) {
		t.Errorf("countingReader saw %d bytes, want %d", cr.n, size)
	}
	if s.drive.gotSize != int64(size) {
		t.Errorf("X-Size = %d, want %d", s.drive.gotSize, size)
	}
}

func TestHandler_MissingAuth(t *testing.T) {
	s := newSetup(t)
	h := defaultHeaders(nil)
	delete(h, "Authorization")
	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""), h)
	if w.Code != 401 {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"auth"`) {
		t.Errorf("body = %s", w.Body.String())
	}
	if s.auth.calls != 0 {
		t.Errorf("auth called %d times, want 0", s.auth.calls)
	}
}

func TestHandler_MalformedAuth(t *testing.T) {
	s := newSetup(t)
	h := defaultHeaders(map[string]string{"Authorization": "Token foo"})
	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""), h)
	if w.Code != 401 {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if s.auth.calls != 0 {
		t.Errorf("auth called %d times, want 0", s.auth.calls)
	}
}

func TestHandler_UnverifiedToken(t *testing.T) {
	s := newSetup(t, func(s *setup) {
		s.auth.err = auth.ErrUnverified
	})
	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""),
		defaultHeaders(nil))
	if w.Code != 401 {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"auth"`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

func TestHandler_OtherTokenError(t *testing.T) {
	s := newSetup(t, func(s *setup) {
		s.auth.err = errors.New("signature invalid")
	})
	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""),
		defaultHeaders(nil))
	if w.Code != 401 {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	// Must not leak server-side error reason
	if strings.Contains(w.Body.String(), "signature") {
		t.Errorf("body leaks internal error: %s", w.Body.String())
	}
}

func TestHandler_WindowClosed_After(t *testing.T) {
	s := newSetup(t, func(s *setup) {
		after := time.Date(2026, 9, 7, 0, 0, 1, 0, time.UTC)
		s.deps.Now = func() time.Time { return after }
	})
	// Re-register with overridden Now
	s.router = gin.New()
	Register(s.router, s.deps)

	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""),
		defaultHeaders(nil))
	if w.Code != 403 {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"upload_closed"`) {
		t.Errorf("body = %s", w.Body.String())
	}
	if s.auth.calls != 0 {
		t.Errorf("auth called %d times, want 0", s.auth.calls)
	}
}

func TestHandler_WindowClosed_Before(t *testing.T) {
	s := newSetup(t, func(s *setup) {
		before := time.Date(2026, 9, 1, 23, 59, 59, 0, time.UTC)
		s.deps.Now = func() time.Time { return before }
	})
	s.router = gin.New()
	Register(s.router, s.deps)

	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""),
		defaultHeaders(nil))
	if w.Code != 403 {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	if s.auth.calls != 0 {
		t.Errorf("auth called %d times, want 0", s.auth.calls)
	}
}

func TestHandler_BadMIME(t *testing.T) {
	s := newSetup(t)
	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""),
		defaultHeaders(map[string]string{"Content-Type": "text/plain"}))
	if w.Code != 415 {
		t.Fatalf("status = %d, want 415", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"unsupported_type"`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

func TestHandler_MIME_WithParameter(t *testing.T) {
	// "image/jpeg; charset=binary" should still pass: parameters ignored.
	s := newSetup(t)
	body := bytes.NewReader(make([]byte, 8))
	w := s.do(http.MethodPost, "/api/photos", body,
		defaultHeaders(map[string]string{"Content-Type": "image/JPEG; charset=binary"}))
	if w.Code != 200 {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if s.drive.gotMime != "image/jpeg" {
		t.Errorf("mime recorded = %q, want lowercased image/jpeg", s.drive.gotMime)
	}
}

func TestHandler_EmptyFilename(t *testing.T) {
	s := newSetup(t)
	h := defaultHeaders(nil)
	h["X-Filename"] = ""
	w := s.do(http.MethodPost, "/api/photos", bytes.NewReader(make([]byte, 4)), h)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if s.drive.gotFilename != "photo.jpg" {
		t.Errorf("filename = %q, want photo.jpg", s.drive.gotFilename)
	}
	var resp map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["name"] != "photo.jpg" {
		t.Errorf("resp name = %q", resp["name"])
	}
}

func TestHandler_FilenameWithSlashes(t *testing.T) {
	s := newSetup(t)
	h := defaultHeaders(map[string]string{"X-Filename": "../etc/passwd"})
	w := s.do(http.MethodPost, "/api/photos", bytes.NewReader(make([]byte, 4)), h)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if strings.ContainsAny(s.drive.gotFilename, "/\\") {
		t.Errorf("filename %q contains slash", s.drive.gotFilename)
	}
	if s.drive.gotFilename == "" {
		t.Errorf("filename empty after sanitize")
	}
}

func TestHandler_EnsureFolderError(t *testing.T) {
	s := newSetup(t, func(s *setup) {
		s.drive.ensureErr = errors.New("drive boom")
	})
	w := s.do(http.MethodPost, "/api/photos", bytes.NewReader(make([]byte, 4)),
		defaultHeaders(nil))
	if w.Code != 500 {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"internal"`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

// FA1: X-Size header exceeds the 50 MiB cap → 413, no Drive calls.
func TestHandler_OversizeXSizeHeader(t *testing.T) {
	s := newSetup(t)
	h := defaultHeaders(map[string]string{
		"X-Size": strconv.FormatInt(MaxPhotoBytes+1, 10),
	})
	w := s.do(http.MethodPost, "/api/photos", bytes.NewReader(make([]byte, 4)), h)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"too_large"`) {
		t.Errorf("body = %s", w.Body.String())
	}
	if s.drive.uploadCalls != 0 {
		t.Errorf("Upload called %d times, want 0", s.drive.uploadCalls)
	}
	if s.drive.ensureCalls != 0 {
		t.Errorf("EnsureFolder called %d times, want 0", s.drive.ensureCalls)
	}
}

// liarReader claims small size but streams more bytes than X-Size advertised,
// to trip http.MaxBytesReader mid-stream.
type liarReader struct {
	remaining int64
}

func (l *liarReader) Read(p []byte) (int, error) {
	if l.remaining <= 0 {
		return 0, io.EOF
	}
	n := len(p)
	if int64(n) > l.remaining {
		n = int(l.remaining)
	}
	l.remaining -= int64(n)
	return n, nil
}

// FA1: body exceeds the cap mid-stream → 413 (uploader returns *http.MaxBytesError).
func TestHandler_BodyExceedsCapMidStream(t *testing.T) {
	s := newSetup(t)
	// Advertise a small size to bypass the early check, but actually stream
	// more than MaxPhotoBytes.
	h := defaultHeaders(map[string]string{"X-Size": "1024"})
	body := &liarReader{remaining: MaxPhotoBytes + (1 << 20)} // 1 MiB over
	w := s.do(http.MethodPost, "/api/photos", body, h)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"too_large"`) {
		t.Errorf("body = %s", w.Body.String())
	}
}

// FC3: sanitizeFilename truncates by runes, not bytes. A string of 250
// multi-byte runes used to be sliced mid-codepoint at byte 200; now it
// returns 200 valid runes.
func TestSanitizeFilename_RuneTruncation(t *testing.T) {
	// 250 copies of the Croatian "č" (2 bytes in UTF-8).
	in := strings.Repeat("č", 250)
	got := sanitizeFilename(in)
	if rc := utf8RuneCount(got); rc != 200 {
		t.Errorf("rune count = %d, want 200", rc)
	}
	if !isValidUTF8(got) {
		t.Errorf("output is not valid UTF-8")
	}
}

// FC3: a name exactly at the 200-rune boundary is returned unchanged.
func TestSanitizeFilename_RuneBoundary(t *testing.T) {
	in := strings.Repeat("č", 200)
	got := sanitizeFilename(in)
	if utf8RuneCount(got) != 200 {
		t.Errorf("rune count = %d, want 200", utf8RuneCount(got))
	}
	if got != in {
		t.Errorf("unexpected modification at boundary")
	}
}

func utf8RuneCount(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

func isValidUTF8(s string) bool {
	for _, r := range s {
		if r == '�' {
			return false
		}
	}
	return true
}

// FC3: token-verify failures must not leak the upstream error message into
// the log line. We capture slog output and assert the sentinel message text
// is absent.
func TestHandler_TokenVerifyFailure_LogIsClassified(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	const secret = "SECRET-INTERNAL-ERR-MSG-DO-NOT-LEAK"
	s := newSetup(t, func(s *setup) {
		s.auth.err = errors.New(secret)
	})
	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""),
		defaultHeaders(nil))
	if w.Code != 401 {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	logged := buf.String()
	if strings.Contains(logged, secret) {
		t.Errorf("log leaks raw error: %s", logged)
	}
	if !strings.Contains(logged, "reason=invalid") {
		t.Errorf("log missing reason field: %s", logged)
	}
}

func TestHandler_UnverifiedToken_LogReason(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	s := newSetup(t, func(s *setup) {
		s.auth.err = auth.ErrUnverified
	})
	w := s.do(http.MethodPost, "/api/photos", strings.NewReader(""),
		defaultHeaders(nil))
	if w.Code != 401 {
		t.Fatalf("status = %d, want 401", w.Code)
	}
	if !strings.Contains(buf.String(), "reason=unverified_email") {
		t.Errorf("log missing reason=unverified_email: %s", buf.String())
	}
}

func TestHandler_UploadError(t *testing.T) {
	s := newSetup(t, func(s *setup) {
		s.drive.uploadErr = errors.New("upload boom")
	})
	w := s.do(http.MethodPost, "/api/photos", bytes.NewReader(make([]byte, 4)),
		defaultHeaders(nil))
	if w.Code != 500 {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}
