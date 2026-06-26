package sheets

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeAppender struct {
	gotSpreadsheet string
	gotRange       string
	gotRow         []any
	err            error
}

func (f *fakeAppender) Append(_ context.Context, spreadsheetID, rangeA1 string, row []any) error {
	f.gotSpreadsheet = spreadsheetID
	f.gotRange = rangeA1
	f.gotRow = row
	return f.err
}

func TestAppendRSVP_Attending(t *testing.T) {
	fa := &fakeAppender{}
	c := &Client{spreadsheetID: "sheet-123", api: fa}
	ts := time.Date(2026, 8, 1, 12, 30, 0, 0, time.UTC)
	err := c.AppendRSVP(context.Background(), RSVPRow{
		Timestamp:           ts,
		Name:                "Ana",
		Attending:           true,
		AdditionalGuestsCSV: "Marko, Lara",
		SourceIPHash:        "abc123",
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if fa.gotSpreadsheet != "sheet-123" {
		t.Errorf("spreadsheet: %q", fa.gotSpreadsheet)
	}
	if fa.gotRange != "Sheet1!A:E" {
		t.Errorf("range: %q", fa.gotRange)
	}
	want := []any{ts.Format(time.RFC3339), "Ana", "TRUE", "Marko, Lara", "abc123"}
	if len(fa.gotRow) != len(want) {
		t.Fatalf("row len %d want %d", len(fa.gotRow), len(want))
	}
	for i := range want {
		if fa.gotRow[i] != want[i] {
			t.Errorf("row[%d]=%v want %v", i, fa.gotRow[i], want[i])
		}
	}
}

func TestAppendRSVP_NotAttending(t *testing.T) {
	fa := &fakeAppender{}
	c := &Client{spreadsheetID: "s", api: fa}
	if err := c.AppendRSVP(context.Background(), RSVPRow{Attending: false}); err != nil {
		t.Fatal(err)
	}
	if fa.gotRow[2] != "FALSE" {
		t.Errorf("attending col = %v", fa.gotRow[2])
	}
}

// TestAppendRSVP_TimestampCarriesZagrebOffset locks in that the timestamp
// column passed to the Sheets API ends with `+02:00` (Europe/Zagreb in August)
// rather than `Z`. CONTRACTS.md requires ISO-8601 with offset.
func TestAppendRSVP_TimestampCarriesZagrebOffset(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Zagreb")
	if err != nil {
		t.Fatalf("load zone: %v", err)
	}
	fa := &fakeAppender{}
	c := &Client{spreadsheetID: "s", api: fa}
	ts := time.Date(2026, 8, 1, 15, 0, 0, 0, loc)
	if err := c.AppendRSVP(context.Background(), RSVPRow{Timestamp: ts}); err != nil {
		t.Fatalf("err: %v", err)
	}
	got, ok := fa.gotRow[0].(string)
	if !ok {
		t.Fatalf("row[0] type = %T, want string", fa.gotRow[0])
	}
	if got != "2026-08-01T15:00:00+02:00" {
		t.Errorf("row[0] = %q, want 2026-08-01T15:00:00+02:00", got)
	}
}

func TestAppendRSVP_PropagatesError(t *testing.T) {
	boom := errors.New("boom")
	c := &Client{spreadsheetID: "s", api: &fakeAppender{err: boom}}
	err := c.AppendRSVP(context.Background(), RSVPRow{})
	if err == nil || !errors.Is(err, boom) {
		t.Fatalf("want wrapped boom, got %v", err)
	}
}
