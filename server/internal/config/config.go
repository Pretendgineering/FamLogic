// Package config reads the server's deployment settings from environment
// variables. Only deployment facts live here (paths, port, public URL);
// everything a family changes lives in the settings catalog (spec 12.11).
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DefaultPort is the port the server listens on when none is set. It is never
// 8080, which the prototype uses.
const DefaultPort = 8090

// Environment variable names.
const (
	EnvDataDir       = "FAMLOGIC_DATA_DIR"
	EnvKeyDir        = "FAMLOGIC_KEY_DIR"
	EnvSetupPassword = "FAMLOGIC_SETUP_PASSWORD"
	EnvPort          = "FAMLOGIC_PORT"
	EnvPublicURL     = "FAMLOGIC_PUBLIC_URL"
	EnvBackupKeep    = "FAMLOGIC_BACKUP_KEEP"
	// EnvDemo turns on demo mode (spec 12.11): made-up family, wiped and rebuilt at every start, nothing sent out.
	EnvDemo = "FAMLOGIC_DEMO"
)

// DefaultBackupKeep is how many daily backups stay in the data folder's
// backups folder (Proposed: two weeks). 0 turns the daily backup off.
const DefaultBackupKeep = 14

// MinSetupPasswordLength is the shortest setup password accepted.
const MinSetupPasswordLength = 12

// Secret is a value that never prints: formatting, logging and JSON all show
// "[hidden]". Use Reveal where the real value is needed.
type Secret string

func (Secret) String() string               { return "[hidden]" }
func (Secret) GoString() string             { return "[hidden]" }
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"[hidden]"`), nil }

// Reveal returns the real value.
func (s Secret) Reveal() string { return string(s) }

// Config is the validated deployment configuration.
type Config struct {
	DataDir   string
	KeyDir    string // the separate key mount (spec OPEN-07)
	Port      int
	PublicURL string // empty when not set
	// SetupPassword guards first-run setup. Empty means setup is turned off.
	SetupPassword Secret
	// Demo is demo mode. It also turns the daily backup off.
	Demo bool
	// BackupKeep is how many daily backups to keep; 0 means none are taken.
	BackupKeep int
}

// Load reads and validates the configuration. getenv is os.Getenv in
// production. Every problem is reported at once, in plain words.
func Load(getenv func(string) string) (Config, error) {
	var problems []string
	c := Config{Port: DefaultPort, BackupKeep: DefaultBackupKeep}

	c.DataDir = strings.TrimSpace(getenv(EnvDataDir))
	if c.DataDir == "" {
		problems = append(problems, EnvDataDir+" is not set. Set it to the folder where FamLogic keeps its data.")
	}

	c.KeyDir = strings.TrimSpace(getenv(EnvKeyDir))
	if c.KeyDir == "" {
		problems = append(problems, EnvKeyDir+" is not set. Set it to a folder on a separate mount, outside the data folder, that holds the master key.")
	}

	if raw := strings.TrimSpace(getenv(EnvPort)); raw != "" {
		p, err := strconv.Atoi(raw)
		switch {
		case err != nil || p < 1 || p > 65535:
			problems = append(problems, fmt.Sprintf("%s is %q. Use a number from 1 to 65535.", EnvPort, raw))
		case p == 8080:
			problems = append(problems, EnvPort+" is 8080, which the prototype uses. Choose another port.")
		default:
			c.Port = p
		}
	}

	if raw := strings.TrimSpace(getenv(EnvPublicURL)); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			problems = append(problems, fmt.Sprintf("%s is %q. Use a full address such as https://famlogic.example.test.", EnvPublicURL, raw))
		} else {
			c.PublicURL = strings.TrimRight(raw, "/")
		}
	}

	if raw := strings.TrimSpace(getenv(EnvBackupKeep)); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 3650 {
			problems = append(problems, fmt.Sprintf("%s is %q. Use a number from 0 (no daily backups) to 3650.", EnvBackupKeep, raw))
		} else {
			c.BackupKeep = n
		}
	}

	switch strings.ToLower(strings.TrimSpace(getenv(EnvDemo))) {
	case "", "0", "false", "no":
	case "1", "true", "yes":
		c.Demo = true
		c.BackupKeep = 0
	default:
		problems = append(problems, fmt.Sprintf("%s is %q. Use 1 to turn demo mode on, or leave it out.", EnvDemo, getenv(EnvDemo)))
	}

	// Taken as typed: spaces are allowed, so it is not trimmed.
	if raw := getenv(EnvSetupPassword); raw != "" {
		if utf8.RuneCountInString(raw) < MinSetupPasswordLength {
			problems = append(problems, fmt.Sprintf("%s is too short. Use at least %d characters.", EnvSetupPassword, MinSetupPasswordLength))
		} else {
			c.SetupPassword = Secret(raw)
		}
	}

	if len(problems) > 0 {
		return Config{}, errors.New(strings.Join(problems, "\n"))
	}
	return c, nil
}
