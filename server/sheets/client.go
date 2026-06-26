// Package sheets wraps the Google Sheets API for appending RSVP rows.
package sheets

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/oauth2/google"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

// Scope used by NewClient. Append requires write access to the spreadsheet.
const Scope = "https://www.googleapis.com/auth/spreadsheets"

// RSVPRow is one row in the RSVP sheet. Field order matches CONTRACTS.md:
// timestamp | name | attending | additional_guests_csv | source_ip_hash.
type RSVPRow struct {
	Timestamp           time.Time
	Name                string
	Attending           bool
	AdditionalGuestsCSV string
	SourceIPHash        string
}

// appender abstracts the single Sheets call we use so unit tests can stub it.
type appender interface {
	Append(ctx context.Context, spreadsheetID, rangeA1 string, row []any) error
}

// Client appends rows to a single Google Sheet.
type Client struct {
	spreadsheetID string
	api           appender
}

// NewClient builds a Sheets client backed by the given service-account JSON.
func NewClient(ctx context.Context, credentialsJSON []byte, spreadsheetID string) (*Client, error) {
	if spreadsheetID == "" {
		return nil, fmt.Errorf("sheets: empty spreadsheetID")
	}
	creds, err := google.CredentialsFromJSON(ctx, credentialsJSON, Scope)
	if err != nil {
		return nil, fmt.Errorf("sheets: credentials: %w", err)
	}
	svc, err := sheets.NewService(ctx, option.WithCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("sheets: new service: %w", err)
	}
	return &Client{
		spreadsheetID: spreadsheetID,
		api:           &realAppender{svc: svc},
	}, nil
}

// AppendRSVP appends one row to Sheet1!A:E using RAW input. Booleans are
// rendered as the literal strings "TRUE" / "FALSE" per CONTRACTS.md.
func (c *Client) AppendRSVP(ctx context.Context, row RSVPRow) error {
	attending := "FALSE"
	if row.Attending {
		attending = "TRUE"
	}
	values := []any{
		row.Timestamp.Format(time.RFC3339),
		row.Name,
		attending,
		row.AdditionalGuestsCSV,
		row.SourceIPHash,
	}
	if err := c.api.Append(ctx, c.spreadsheetID, "Sheet1!A:E", values); err != nil {
		return fmt.Errorf("sheets: append: %w", err)
	}
	return nil
}

type realAppender struct {
	svc *sheets.Service
}

func (r *realAppender) Append(ctx context.Context, spreadsheetID, rangeA1 string, row []any) error {
	vr := &sheets.ValueRange{Values: [][]any{row}}
	_, err := r.svc.Spreadsheets.Values.
		Append(spreadsheetID, rangeA1, vr).
		ValueInputOption("RAW").
		InsertDataOption("INSERT_ROWS").
		Context(ctx).
		Do()
	return err
}
