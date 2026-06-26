package drive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"google.golang.org/api/drive/v3"
)

// fakeDriveAPI is a minimal in-memory stand-in for the Drive API used by tests.
type fakeDriveAPI struct {
	mu          sync.Mutex
	files       []*drive.File // each has Id, Name, Parents
	listCalls   int
	createCalls int
	uploadCalls int
	nextID      int

	uploadErr  error
	createErr  error
	listErr    error
	uploadSeen []uploadObservation
}

type uploadObservation struct {
	Name     string
	Parent   string
	Mime     string
	Size     int64
	BodyRead int64
}

func (f *fakeDriveAPI) newID(prefix string) string {
	f.nextID++
	return prefix + "-" + itoa(f.nextID)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func (f *fakeDriveAPI) listFiles(_ context.Context, query string) ([]*drive.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	if f.listErr != nil {
		return nil, f.listErr
	}
	parent, name, mime, _ := parseFakeQuery(query)
	var out []*drive.File
	for _, file := range f.files {
		if !contains(file.Parents, parent) {
			continue
		}
		if name != "" && file.Name != name {
			continue
		}
		if mime != "" && file.MimeType != mime {
			continue
		}
		out = append(out, file)
	}
	return out, nil
}

func (f *fakeDriveAPI) createFile(_ context.Context, meta *drive.File) (*drive.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}
	created := &drive.File{
		Id:       f.newID("folder"),
		Name:     meta.Name,
		Parents:  meta.Parents,
		MimeType: meta.MimeType,
	}
	f.files = append(f.files, created)
	return created, nil
}

func (f *fakeDriveAPI) uploadFile(_ context.Context, meta *drive.File, body io.Reader, mime string, size int64) (*drive.File, error) {
	f.mu.Lock()
	f.uploadCalls++
	if f.uploadErr != nil {
		f.mu.Unlock()
		return nil, f.uploadErr
	}
	f.mu.Unlock()

	// Drain the body to confirm streaming (and to count bytes).
	n, err := io.Copy(io.Discard, body)
	if err != nil {
		return nil, err
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	parent := ""
	if len(meta.Parents) > 0 {
		parent = meta.Parents[0]
	}
	f.uploadSeen = append(f.uploadSeen, uploadObservation{
		Name: meta.Name, Parent: parent, Mime: mime, Size: size, BodyRead: n,
	})
	created := &drive.File{
		Id:      f.newID("file"),
		Name:    meta.Name,
		Parents: meta.Parents,
	}
	f.files = append(f.files, created)
	return created, nil
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// parseFakeQuery extracts (parent, name, mime, trashed) from queries the
// production code emits. It is intentionally minimal — only what tests need.
func parseFakeQuery(q string) (parent, name, mime string, trashed bool) {
	// "'PARENT' in parents and name = 'NAME' and mimeType = 'MIME' and trashed = false"
	// or "'PARENT' in parents and trashed = false"
	parent = between(q, "'", "' in parents")
	if idx := strings.Index(q, "name = '"); idx >= 0 {
		rest := q[idx+len("name = '"):]
		end := strings.Index(rest, "'")
		if end >= 0 {
			name = rest[:end]
		}
	}
	if idx := strings.Index(q, "mimeType = '"); idx >= 0 {
		rest := q[idx+len("mimeType = '"):]
		end := strings.Index(rest, "'")
		if end >= 0 {
			mime = rest[:end]
		}
	}
	trashed = strings.Contains(q, "trashed = false")
	return
}

func between(s, a, b string) string {
	i := strings.Index(s, a)
	if i < 0 {
		return ""
	}
	rest := s[i+len(a):]
	j := strings.Index(rest, b)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func newTestClient(api driveAPI) *Client {
	return &Client{parentFolderID: "PARENT", api: api, cache: map[string]string{}}
}

func TestEnsureFolder_CreatesWhenAbsent(t *testing.T) {
	api := &fakeDriveAPI{}
	c := newTestClient(api)
	id, err := c.EnsureFolder(context.Background(), "Guest@Example.com")
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("empty id")
	}
	if api.createCalls != 1 {
		t.Errorf("create calls = %d", api.createCalls)
	}
	// Stored under the lowercased email.
	if c.cache["guest@example.com"] != id {
		t.Errorf("cache miss: %v", c.cache)
	}
}

func TestEnsureFolder_ReusesExisting(t *testing.T) {
	api := &fakeDriveAPI{files: []*drive.File{
		{Id: "pre-existing", Name: "guest@example.com", Parents: []string{"PARENT"}, MimeType: folderMime},
	}}
	c := newTestClient(api)
	id, err := c.EnsureFolder(context.Background(), "guest@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if id != "pre-existing" {
		t.Errorf("id = %q", id)
	}
	if api.createCalls != 0 {
		t.Errorf("should not have created: %d", api.createCalls)
	}
}

func TestEnsureFolder_CacheAvoidsSecondCall(t *testing.T) {
	api := &fakeDriveAPI{}
	c := newTestClient(api)
	id1, err := c.EnsureFolder(context.Background(), "a@b.com")
	if err != nil {
		t.Fatal(err)
	}
	listsAfterFirst := api.listCalls
	id2, err := c.EnsureFolder(context.Background(), "A@B.com")
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 {
		t.Errorf("ids differ: %q vs %q", id1, id2)
	}
	if api.listCalls != listsAfterFirst {
		t.Errorf("expected cache hit; list calls grew %d -> %d", listsAfterFirst, api.listCalls)
	}
}

func TestEnsureFolder_EmptyEmail(t *testing.T) {
	c := newTestClient(&fakeDriveAPI{})
	if _, err := c.EnsureFolder(context.Background(), "  "); err == nil {
		t.Fatal("want error")
	}
}

// FA2: concurrent EnsureFolder calls for the same email share a single
// list+create round-trip via singleflight.
func TestEnsureFolder_SingleflightCollapsesConcurrent(t *testing.T) {
	const N = 8
	gate := make(chan struct{})
	api := &gatedDriveAPI{gate: gate}
	c := newTestClient(api)

	var wg sync.WaitGroup
	ids := make([]string, N)
	errs := make([]error, N)
	start := make(chan struct{})
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			id, err := c.EnsureFolder(context.Background(), "alice@example.com")
			ids[i] = id
			errs[i] = err
		}(i)
	}
	close(start)
	// Wait briefly so goroutines all block on the gated listFiles call.
	// Then release them; singleflight should keep only one in flight.
	// Repeated polling avoids a flaky timing assumption.
	for {
		api.mu.Lock()
		inFlight := api.listInFlight
		api.mu.Unlock()
		if inFlight >= 1 {
			break
		}
	}
	close(gate)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("goroutine %d: %v", i, err)
		}
	}
	first := ids[0]
	if first == "" {
		t.Fatal("empty id")
	}
	for i, id := range ids {
		if id != first {
			t.Errorf("ids[%d]=%q want %q", i, id, first)
		}
	}
	if api.listCalls != 1 {
		t.Errorf("listCalls = %d, want 1 (singleflight collapsed)", api.listCalls)
	}
	if api.createCalls != 1 {
		t.Errorf("createCalls = %d, want 1", api.createCalls)
	}
}

// gatedDriveAPI blocks the first listFiles call on a channel so we can pile
// up concurrent EnsureFolder callers before any of them returns.
type gatedDriveAPI struct {
	mu            sync.Mutex
	listCalls     int
	createCalls   int
	listInFlight  int
	nextID        int
	gate          chan struct{}
}

func (g *gatedDriveAPI) listFiles(_ context.Context, _ string) ([]*drive.File, error) {
	g.mu.Lock()
	g.listCalls++
	g.listInFlight++
	g.mu.Unlock()
	<-g.gate
	g.mu.Lock()
	g.listInFlight--
	g.mu.Unlock()
	return nil, nil
}

func (g *gatedDriveAPI) createFile(_ context.Context, meta *drive.File) (*drive.File, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.createCalls++
	g.nextID++
	return &drive.File{Id: itoa(g.nextID), Name: meta.Name, Parents: meta.Parents}, nil
}

func (g *gatedDriveAPI) uploadFile(_ context.Context, _ *drive.File, _ io.Reader, _ string, _ int64) (*drive.File, error) {
	return nil, errors.New("not used")
}

func TestEnsureFolder_ListError(t *testing.T) {
	api := &fakeDriveAPI{listErr: errors.New("nope")}
	c := newTestClient(api)
	if _, err := c.EnsureFolder(context.Background(), "g@x.com"); err == nil {
		t.Fatal("want error")
	}
}

func TestUpload_NoCollision(t *testing.T) {
	api := &fakeDriveAPI{}
	c := newTestClient(api)
	id, err := c.Upload(context.Background(), "FOLDER", "photo.jpg", "image/jpeg", 5, strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("empty id")
	}
	if api.uploadSeen[0].Name != "photo.jpg" {
		t.Errorf("name = %q", api.uploadSeen[0].Name)
	}
	if api.uploadSeen[0].BodyRead != 5 {
		t.Errorf("body bytes = %d", api.uploadSeen[0].BodyRead)
	}
}

func TestUpload_CollisionSuffixes(t *testing.T) {
	api := &fakeDriveAPI{files: []*drive.File{
		{Id: "x1", Name: "photo.jpg", Parents: []string{"FOLDER"}},
		{Id: "x2", Name: "photo (2).jpg", Parents: []string{"FOLDER"}},
	}}
	c := newTestClient(api)
	id, err := c.Upload(context.Background(), "FOLDER", "photo.jpg", "image/jpeg", 1, strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("empty id")
	}
	if got := api.uploadSeen[0].Name; got != "photo (3).jpg" {
		t.Errorf("name = %q want photo (3).jpg", got)
	}
}

func TestUpload_NoExtension(t *testing.T) {
	api := &fakeDriveAPI{files: []*drive.File{
		{Id: "x1", Name: "IMG_0001", Parents: []string{"FOLDER"}},
	}}
	c := newTestClient(api)
	_, err := c.Upload(context.Background(), "FOLDER", "IMG_0001", "image/jpeg", 1, strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if got := api.uploadSeen[0].Name; got != "IMG_0001 (2)" {
		t.Errorf("name = %q", got)
	}
}

func TestUpload_HiddenFileNoExt(t *testing.T) {
	if base, ext := splitExt(".hidden"); base != ".hidden" || ext != "" {
		t.Errorf("splitExt(.hidden) = %q,%q", base, ext)
	}
	if base, ext := splitExt("a.b.c"); base != "a.b" || ext != ".c" {
		t.Errorf("splitExt(a.b.c) = %q,%q", base, ext)
	}
}

func TestUpload_UploadError(t *testing.T) {
	api := &fakeDriveAPI{uploadErr: errors.New("boom")}
	c := newTestClient(api)
	_, err := c.Upload(context.Background(), "FOLDER", "p.jpg", "image/jpeg", 1, strings.NewReader("x"))
	if err == nil {
		t.Fatal("want error")
	}
}

func TestUpload_RejectsEmptyArgs(t *testing.T) {
	c := newTestClient(&fakeDriveAPI{})
	if _, err := c.Upload(context.Background(), "", "p.jpg", "image/jpeg", 1, strings.NewReader("x")); err == nil {
		t.Fatal("want error for empty folderID")
	}
	if _, err := c.Upload(context.Background(), "FOLDER", "", "image/jpeg", 1, strings.NewReader("x")); err == nil {
		t.Fatal("want error for empty filename")
	}
}

// FC2: uniqueName falls back to a nanosecond-suffixed candidate once the
// numeric range 2..9999 is exhausted.
func TestUniqueName_FallbackAfterRangeExhausted(t *testing.T) {
	taken := make(map[string]bool, 9999)
	taken["photo.jpg"] = true
	for i := 2; i <= 9999; i++ {
		taken[fmt.Sprintf("photo (%d).jpg", i)] = true
	}
	got := uniqueName("photo.jpg", taken)
	// Must not be one of the exhausted candidates.
	if taken[got] {
		t.Fatalf("uniqueName returned an already-taken name: %q", got)
	}
	// Must follow the nanosecond fallback shape `photo (<digits>).jpg` with
	// a number well beyond 9999.
	if !strings.HasPrefix(got, "photo (") || !strings.HasSuffix(got, ").jpg") {
		t.Fatalf("uniqueName fallback shape wrong: %q", got)
	}
}

// FC2: EnsureFolder rejects clearly-malformed emails before touching Drive.
func TestEnsureFolder_RejectsInvalidEmail(t *testing.T) {
	for _, email := range []string{"alice", "al'ice@x.com", "no-at-sign", "@x.com", "alice@"} {
		api := &fakeDriveAPI{}
		c := newTestClient(api)
		if _, err := c.EnsureFolder(context.Background(), email); err == nil {
			t.Errorf("EnsureFolder(%q) want error, got nil", email)
		}
		if api.listCalls != 0 || api.createCalls != 0 {
			t.Errorf("EnsureFolder(%q) called Drive: list=%d create=%d", email, api.listCalls, api.createCalls)
		}
	}
}

// FC2: a normal email still works.
func TestEnsureFolder_AcceptsValidEmail(t *testing.T) {
	api := &fakeDriveAPI{}
	c := newTestClient(api)
	if _, err := c.EnsureFolder(context.Background(), "alice@example.com"); err != nil {
		t.Fatalf("EnsureFolder: %v", err)
	}
}

func TestEscapeDriveQ(t *testing.T) {
	if got := escapeDriveQ(`O'Brien`); got != `O\'Brien` {
		t.Errorf("got %q", got)
	}
	if got := escapeDriveQ(`a\b`); got != `a\\b` {
		t.Errorf("got %q", got)
	}
}
