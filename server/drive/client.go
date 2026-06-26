// Package drive wraps the Google Drive API for per-uploader folder
// management and resumable streaming uploads.
package drive

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2/google"
	"golang.org/x/sync/singleflight"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

// FC2: defense-in-depth check before we interpolate `email` into a Drive
// query. escapeDriveQ already handles single quotes, but rejecting bizarre
// inputs early keeps the query simple and predictable.
var emailValid = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// Scope used by NewClient. drive.file is sufficient because the SA only ever
// touches files it itself created under DRIVE_PARENT_FOLDER_ID.
const Scope = "https://www.googleapis.com/auth/drive.file"

const folderMime = "application/vnd.google-apps.folder"

// driveAPI abstracts the subset of the Drive v3 surface we use, so unit
// tests can pass a fake.
type driveAPI interface {
	listFiles(ctx context.Context, query string) ([]*drive.File, error)
	createFile(ctx context.Context, meta *drive.File) (*drive.File, error)
	uploadFile(ctx context.Context, meta *drive.File, body io.Reader, mime string, size int64) (*drive.File, error)
}

// Client manages a single Drive parent folder and per-email subfolders.
type Client struct {
	parentFolderID string
	api            driveAPI

	// FA2: cache reads/writes happen inside a singleflight critical section
	// keyed on the lowercased email, so concurrent EnsureFolder calls for the
	// same email share one list+create round-trip. A plain Mutex is enough
	// because we never hold it across an API call.
	mu    sync.Mutex
	cache map[string]string // lowercased email → folder ID
	sf    singleflight.Group
}

// NewClient builds a Drive client backed by the given service-account JSON.
func NewClient(ctx context.Context, credentialsJSON []byte, parentFolderID string) (*Client, error) {
	if parentFolderID == "" {
		return nil, fmt.Errorf("drive: empty parentFolderID")
	}
	creds, err := google.CredentialsFromJSON(ctx, credentialsJSON, Scope)
	if err != nil {
		return nil, fmt.Errorf("drive: credentials: %w", err)
	}
	svc, err := drive.NewService(ctx, option.WithCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("drive: new service: %w", err)
	}
	return &Client{
		parentFolderID: parentFolderID,
		api:            &realDriveAPI{svc: svc},
		cache:          make(map[string]string),
	}, nil
}

// EnsureFolder returns the Drive folder ID for the given email, creating
// the folder under the parent if it doesn't yet exist. Email is lowercased
// defensively. Lookups are cached in-process.
func (c *Client) EnsureFolder(ctx context.Context, email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", fmt.Errorf("drive: empty email")
	}
	if !emailValid.MatchString(email) {
		return "", fmt.Errorf("drive: invalid email")
	}

	// FA2: collapse concurrent lookups for the same email into one in-flight
	// call. singleflight serializes the closure by key; the cache check
	// inside avoids a redundant list+create if a previous winner already
	// populated it.
	v, err, _ := c.sf.Do(email, func() (any, error) {
		c.mu.Lock()
		if id, ok := c.cache[email]; ok {
			c.mu.Unlock()
			return id, nil
		}
		c.mu.Unlock()

		q := fmt.Sprintf(
			"'%s' in parents and name = '%s' and mimeType = '%s' and trashed = false",
			escapeDriveQ(c.parentFolderID), escapeDriveQ(email), folderMime,
		)
		files, err := c.api.listFiles(ctx, q)
		if err != nil {
			return "", fmt.Errorf("drive: list folder: %w", err)
		}

		var folderID string
		if len(files) > 0 {
			folderID = files[0].Id
		} else {
			created, err := c.api.createFile(ctx, &drive.File{
				Name:     email,
				Parents:  []string{c.parentFolderID},
				MimeType: folderMime,
			})
			if err != nil {
				return "", fmt.Errorf("drive: create folder: %w", err)
			}
			folderID = created.Id
		}

		c.mu.Lock()
		c.cache[email] = folderID
		c.mu.Unlock()
		return folderID, nil
	})
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

// Upload streams body into a new Drive file under folderID. The original
// filename is preserved; if a collision exists the base name gets ` (2)`,
// ` (3)`, … appended until unique.
func (c *Client) Upload(ctx context.Context, folderID, filename, mime string, size int64, body io.Reader) (string, error) {
	if folderID == "" {
		return "", fmt.Errorf("drive: empty folderID")
	}
	if filename == "" {
		return "", fmt.Errorf("drive: empty filename")
	}

	existing, err := c.listFolderNames(ctx, folderID)
	if err != nil {
		return "", err
	}
	name := uniqueName(filename, existing)

	meta := &drive.File{
		Name:    name,
		Parents: []string{folderID},
	}
	f, err := c.api.uploadFile(ctx, meta, body, mime, size)
	if err != nil {
		return "", fmt.Errorf("drive: upload: %w", err)
	}
	return f.Id, nil
}

func (c *Client) listFolderNames(ctx context.Context, folderID string) (map[string]bool, error) {
	q := fmt.Sprintf("'%s' in parents and trashed = false", escapeDriveQ(folderID))
	files, err := c.api.listFiles(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("drive: list folder contents: %w", err)
	}
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		seen[f.Name] = true
	}
	return seen, nil
}

// uniqueName returns filename if not in taken, else appends ` (2)`, ` (3)`, …
// to the base name (before the last `.`) until unique.
func uniqueName(filename string, taken map[string]bool) string {
	if !taken[filename] {
		return filename
	}
	base, ext := splitExt(filename)
	// FC2: bound the suffix loop so a pathological folder (or a bug elsewhere
	// that returns the same name repeatedly) cannot spin a goroutine forever.
	// After 9998 attempts fall back to a nanosecond-suffixed name, which is
	// effectively guaranteed unique.
	for i := 2; i <= 9999; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if !taken[candidate] {
			return candidate
		}
	}
	return fmt.Sprintf("%s (%d)%s", base, time.Now().UnixNano(), ext)
}

// splitExt splits a filename into base and extension (including the dot).
// Hidden files (".foo") are treated as having no extension.
func splitExt(name string) (base, ext string) {
	i := strings.LastIndex(name, ".")
	if i <= 0 {
		return name, ""
	}
	return name[:i], name[i:]
}

// escapeDriveQ escapes a single value for use inside Drive's query string
// (which is single-quote-delimited; backslashes and single quotes must be
// escaped).
func escapeDriveQ(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return s
}

// realDriveAPI is the Drive v3 implementation used in production.
type realDriveAPI struct {
	svc *drive.Service
}

func (r *realDriveAPI) listFiles(ctx context.Context, query string) ([]*drive.File, error) {
	var out []*drive.File
	call := r.svc.Files.List().
		Q(query).
		Fields("nextPageToken, files(id, name)").
		PageSize(1000).
		Context(ctx)
	err := call.Pages(ctx, func(resp *drive.FileList) error {
		out = append(out, resp.Files...)
		return nil
	})
	return out, err
}

func (r *realDriveAPI) createFile(ctx context.Context, meta *drive.File) (*drive.File, error) {
	return r.svc.Files.Create(meta).Fields("id, name").Context(ctx).Do()
}

func (r *realDriveAPI) uploadFile(ctx context.Context, meta *drive.File, body io.Reader, mime string, size int64) (*drive.File, error) {
	// Media() with an io.Reader streams the body in chunks under the hood
	// without buffering. ResumableMedia() would require io.ReaderAt (random
	// access) which we deliberately do not have — the body comes straight
	// from c.Request.Body. size is currently unused; we keep it on the
	// signature so the handler can pass through Content-Length for logs.
	_ = size
	return r.svc.Files.Create(meta).
		Fields("id, name").
		Media(body, googleapi.ContentType(mime)).
		Context(ctx).
		Do()
}
