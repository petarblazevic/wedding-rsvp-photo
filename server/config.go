package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"
)

// NOTE for parent / Track FC integration: when wiring `rsvp.Deps` in main.go,
// add `Zone: cfg.Zone` to the literal so the RSVP handler stamps rows in
// Europe/Zagreb. FB intentionally does not edit main.go to avoid conflicting
// with FA which is also editing that file.

// Config holds every runtime setting loaded from the environment. The field
// names mirror CONTRACTS.md "Env vars — server" so cross-referencing is
// trivial.
type Config struct {
	CredentialsJSON     string
	SheetID             string
	DriveParentFolderID string
	AllowedOrigin       string
	RSVPDeadline        time.Time
	UploadOpen          time.Time
	UploadClose         time.Time
	IPHashSalt          string
	Port                string
	OAuthAudience       string
	// Zone is the project's canonical time zone (Europe/Zagreb). All pinned
	// dates loaded by Load() are normalized into this zone via `.In(Zone)` so
	// downstream comparisons and timestamp stamping share one offset.
	Zone *time.Location
}

// Load reads every env var documented in CONTRACTS.md, in the order they
// appear there. Missing required values and unparseable timestamps are
// collected into a single returned error so the operator sees the whole
// picture instead of fixing one var at a time.
func Load() (Config, error) {
	var cfg Config
	var issues []string

	loc, err := time.LoadLocation("Europe/Zagreb")
	if err != nil {
		issues = append(issues, fmt.Sprintf("config: load Europe/Zagreb: %v", err))
		// Fall back to UTC so downstream `.In(loc)` calls don't panic; the
		// load error already prevents the process from starting.
		loc = time.UTC
	}
	cfg.Zone = loc

	requireStr := func(name string, dst *string) {
		v := os.Getenv(name)
		if v == "" {
			issues = append(issues, fmt.Sprintf("%s is required", name))
			return
		}
		*dst = v
	}

	requireTime := func(name string, dst *time.Time) {
		v := os.Getenv(name)
		if v == "" {
			issues = append(issues, fmt.Sprintf("config: %s is required", name))
			return
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			issues = append(issues, fmt.Sprintf("config: %s: invalid RFC3339 (%v)", name, err))
			return
		}
		*dst = t.In(loc)
	}

	requireStr("GOOGLE_APPLICATION_CREDENTIALS_JSON", &cfg.CredentialsJSON)
	requireStr("SHEET_ID", &cfg.SheetID)
	requireStr("DRIVE_PARENT_FOLDER_ID", &cfg.DriveParentFolderID)
	requireStr("ALLOWED_ORIGIN", &cfg.AllowedOrigin)
	requireTime("RSVP_DEADLINE", &cfg.RSVPDeadline)
	requireTime("UPLOAD_OPEN", &cfg.UploadOpen)
	requireTime("UPLOAD_CLOSE", &cfg.UploadClose)
	requireStr("IP_HASH_SALT", &cfg.IPHashSalt)

	cfg.Port = os.Getenv("PORT")
	if cfg.Port == "" {
		cfg.Port = "8080"
	}

	requireStr("GOOGLE_OAUTH_AUDIENCE", &cfg.OAuthAudience)

	if len(issues) > 0 {
		return Config{}, errors.New("config: " + strings.Join(issues, "; "))
	}

	// FC1: surface the dev-only CORS wildcard as a one-shot startup warning so
	// production deploys can be spotted in the logs.
	if cfg.AllowedOrigin == "*" {
		slog.Warn(`config: ALLOWED_ORIGIN="*" is a dev-only setting; browsers will refuse to send Authorization on photo uploads.`)
	}
	return cfg, nil
}
