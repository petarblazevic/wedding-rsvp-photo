//go:build integration

package sheets

import (
	"context"
	"os"
	"testing"
	"time"
)

// Append a single test row to the configured spreadsheet. Requires:
//   - GOOGLE_APPLICATION_CREDENTIALS_JSON
//   - SHEET_ID
func TestIntegration_AppendRSVP(t *testing.T) {
	credsJSON := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS_JSON")
	sheetID := os.Getenv("SHEET_ID")
	if credsJSON == "" || sheetID == "" {
		t.Skip("GOOGLE_APPLICATION_CREDENTIALS_JSON and SHEET_ID required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	c, err := NewClient(ctx, []byte(credsJSON), sheetID)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	err = c.AppendRSVP(ctx, RSVPRow{
		Timestamp:           time.Now(),
		Name:                "Integration Test",
		Attending:           true,
		AdditionalGuestsCSV: "Marko, Lara",
		SourceIPHash:        "deadbeef",
	})
	if err != nil {
		t.Fatalf("append: %v", err)
	}
}
