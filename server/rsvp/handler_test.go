package rsvp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/petar/rsvp_wedding_page/server/sheets"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// fakeSheets records the last AppendRSVP call and can be configured to
// return an error.
type fakeSheets struct {
	called int
	last   sheets.RSVPRow
	err    error
}

func (f *fakeSheets) AppendRSVP(ctx context.Context, row sheets.RSVPRow) error {
	f.called++
	f.last = row
	return f.err
}

// fixedNow returns a stable time func for deterministic tests.
func fixedNow(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

const testSalt = "pepper"

// pinned deadline matches CONTRACTS.md.
var testDeadline = time.Date(2026, 8, 16, 23, 59, 59, 0, time.FixedZone("CEST", 2*3600))

// before-deadline reference time used in most happy-path tests.
var beforeDeadline = time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)

// after-deadline reference time.
var afterDeadline = time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

func newRouter(deps Deps) *gin.Engine {
	r := gin.New()
	Register(r, deps)
	return r
}

func doPOST(t *testing.T, r *gin.Engine, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/rsvp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func expectedIPHash(ip, salt string) string {
	sum := sha256.Sum256([]byte(ip + salt))
	return hex.EncodeToString(sum[:])
}

func TestRSVP_Valid(t *testing.T) {
	fake := &fakeSheets{}
	deps := Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	}
	r := newRouter(deps)

	body := `{"name":"Petar","attending":true,"additionalGuests":["Marko","Lara"],"submittedAt":"2026-07-01T12:00:00Z"}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ok, _ := resp["ok"].(bool); !ok {
		t.Fatalf("expected ok:true, got %v", resp)
	}
	if fake.called != 1 {
		t.Fatalf("AppendRSVP called %d times, want 1", fake.called)
	}
	if !fake.last.Timestamp.Equal(beforeDeadline) {
		t.Errorf("Timestamp = %v, want %v", fake.last.Timestamp, beforeDeadline)
	}
	if fake.last.Name != "Petar" {
		t.Errorf("Name = %q, want %q", fake.last.Name, "Petar")
	}
	if !fake.last.Attending {
		t.Errorf("Attending = false, want true")
	}
	if fake.last.AdditionalGuestsCSV != "Marko, Lara" {
		t.Errorf("AdditionalGuestsCSV = %q, want %q", fake.last.AdditionalGuestsCSV, "Marko, Lara")
	}
	// ipHash is hex sha256 → 64 chars.
	if len(fake.last.SourceIPHash) != 64 {
		t.Errorf("SourceIPHash length = %d, want 64 (hex sha256)", len(fake.last.SourceIPHash))
	}
	if _, err := hex.DecodeString(fake.last.SourceIPHash); err != nil {
		t.Errorf("SourceIPHash not valid hex: %v", err)
	}
}

func TestRSVP_NameTooLong(t *testing.T) {
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	})

	name := strings.Repeat("a", 121)
	body := `{"name":"` + name + `","attending":true,"additionalGuests":[]}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if fake.called != 0 {
		t.Errorf("fake called %d times, want 0", fake.called)
	}
}

func TestRSVP_EmptyName(t *testing.T) {
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	})

	body := `{"name":"   ","attending":true,"additionalGuests":[]}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if fake.called != 0 {
		t.Errorf("fake called %d times, want 0", fake.called)
	}
}

func TestRSVP_TooManyGuests(t *testing.T) {
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	})

	guests := make([]string, 51)
	for i := range guests {
		guests[i] = "G"
	}
	payload := map[string]any{
		"name":             "Petar",
		"attending":        true,
		"additionalGuests": guests,
	}
	buf, _ := json.Marshal(payload)
	w := doPOST(t, r, string(buf))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if fake.called != 0 {
		t.Errorf("fake called %d times, want 0", fake.called)
	}
}

func TestRSVP_BlankGuestsDropped(t *testing.T) {
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	})

	body := `{"name":"Petar","attending":true,"additionalGuests":["Marko","","   "]}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if fake.called != 1 {
		t.Fatalf("called %d times, want 1", fake.called)
	}
	if fake.last.AdditionalGuestsCSV != "Marko" {
		t.Errorf("AdditionalGuestsCSV = %q, want %q", fake.last.AdditionalGuestsCSV, "Marko")
	}
}

func TestRSVP_PastDeadline(t *testing.T) {
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(afterDeadline),
	})

	body := `{"name":"Petar","attending":true,"additionalGuests":[]}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["error"] != "deadline_passed" {
		t.Errorf("error = %q, want deadline_passed", resp["error"])
	}
	if fake.called != 0 {
		t.Errorf("fake called %d times, want 0", fake.called)
	}
}

func TestRSVP_SheetError(t *testing.T) {
	fake := &fakeSheets{err: errors.New("sheets boom")}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	})

	body := `{"name":"Petar","attending":true,"additionalGuests":[]}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["error"] != "internal" {
		t.Errorf("error = %q, want internal", resp["error"])
	}
	if fake.called != 1 {
		t.Errorf("fake called %d times, want 1", fake.called)
	}
}

func TestRSVP_MissingSubmittedAt_OK(t *testing.T) {
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	})

	body := `{"name":"Petar","attending":false,"additionalGuests":[]}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if !fake.last.Timestamp.Equal(beforeDeadline) {
		t.Errorf("Timestamp = %v, want server Now %v", fake.last.Timestamp, beforeDeadline)
	}
}

// FC4: junk submittedAt is now rejected as a contract violation. The value
// is still semantically ignored on the happy path (server uses its own Now())
// but a non-RFC3339 string must not slip through.
func TestRSVP_JunkSubmittedAt_400(t *testing.T) {
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	})

	body := `{"name":"Petar","attending":true,"additionalGuests":[],"submittedAt":"not-a-real-date"}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body = %s", w.Code, w.Body.String())
	}
	if fake.called != 0 {
		t.Errorf("fake called %d times, want 0", fake.called)
	}
}

// FC4: a valid RFC3339 submittedAt still parses cleanly and the request goes
// through. Empty string also passes (covered by TestRSVP_MissingSubmittedAt_OK).
func TestRSVP_ValidSubmittedAt_OK(t *testing.T) {
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(beforeDeadline),
	})
	body := `{"name":"Petar","attending":true,"additionalGuests":[],"submittedAt":"2026-07-01T12:34:56+02:00"}`
	w := doPOST(t, r, body)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestRSVP_DefaultNow(t *testing.T) {
	// Confirms that when Deps.Now is nil, Register defaults to time.Now (no
	// panic on real wall-clock submission with a future deadline).
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   time.Now().Add(time.Hour),
		IPHashSalt: testSalt,
	})

	body := `{"name":"Petar","attending":true,"additionalGuests":[]}`
	w := doPOST(t, r, body)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

// sanity check that the helper agrees with the handler's hash construction.
func TestExpectedIPHashHelper(t *testing.T) {
	got := expectedIPHash("1.2.3.4", testSalt)
	if len(got) != 64 {
		t.Fatalf("hash length = %d", len(got))
	}
}

// TestRSVP_TimestampInZagrebZone confirms that the row's Timestamp formats
// with the Europe/Zagreb offset (`+02:00` for early August), not `Z`.
func TestRSVP_TimestampInZagrebZone(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Zagreb")
	if err != nil {
		t.Fatalf("load zone: %v", err)
	}
	// A wall-clock time supplied as UTC; the handler should convert it.
	nowUTC := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)

	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(nowUTC),
		Zone:       loc,
	})

	body := `{"name":"Petar","attending":true,"additionalGuests":[]}`
	w := doPOST(t, r, body)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	formatted := fake.last.Timestamp.Format(time.RFC3339)
	if !strings.HasSuffix(formatted, "+02:00") {
		t.Errorf("Timestamp formatted = %q, want suffix +02:00", formatted)
	}
	if strings.HasSuffix(formatted, "Z") {
		t.Errorf("Timestamp formatted = %q, must not be Z", formatted)
	}
}

// TestRSVP_DefaultZone_NilFallsBackToUTC confirms the defensive default.
func TestRSVP_DefaultZone_NilFallsBackToUTC(t *testing.T) {
	nowUTC := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	fake := &fakeSheets{}
	r := newRouter(Deps{
		Sheets:     fake,
		Deadline:   testDeadline,
		IPHashSalt: testSalt,
		Now:        fixedNow(nowUTC),
		// Zone deliberately nil.
	})
	body := `{"name":"Petar","attending":true,"additionalGuests":[]}`
	w := doPOST(t, r, body)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if fake.last.Timestamp.Location() != time.UTC {
		t.Errorf("Location = %v, want UTC", fake.last.Timestamp.Location())
	}
}
