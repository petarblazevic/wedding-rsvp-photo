//go:build integration

package drive

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"
)

// Round-trips a 100 KB blob through the real Drive API. Requires:
//   - GOOGLE_APPLICATION_CREDENTIALS_JSON: service-account JSON content
//   - DRIVE_PARENT_FOLDER_ID: parent folder shared with the SA
// Run with:  go test -tags=integration ./drive/...
func TestIntegration_DriveRoundTrip(t *testing.T) {
	credsJSON := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS_JSON")
	parent := os.Getenv("DRIVE_PARENT_FOLDER_ID")
	if credsJSON == "" || parent == "" {
		t.Skip("GOOGLE_APPLICATION_CREDENTIALS_JSON and DRIVE_PARENT_FOLDER_ID required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	c, err := NewClient(ctx, []byte(credsJSON), parent)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	email := fmt.Sprintf("integration-%d@example.com", time.Now().UnixNano())
	folderID, err := c.EnsureFolder(ctx, email)
	if err != nil {
		t.Fatalf("ensure folder: %v", err)
	}
	t.Logf("folder: %s", folderID)

	buf := make([]byte, 100*1024)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("rand: %v", err)
	}
	fname := fmt.Sprintf("test-%d.bin", time.Now().UnixNano())
	id, err := c.Upload(ctx, folderID, fname, "application/octet-stream", int64(len(buf)), bytes.NewReader(buf))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	t.Logf("uploaded file: %s", id)
}
