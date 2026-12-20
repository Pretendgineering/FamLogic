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
)

// DefaultPort is the port the server listens on when none is set. It is never
// 8080, which the prototype uses.
const DefaultPort = 8090

// Environment variable names.
const (
	EnvDataDir   = "FAMLOGIC_DATA_DIR"
	EnvKeyDir    = "FAMLOGIC_KEY_DIR"
	EnvPort      = "FAMLOGIC_PORT"
	EnvPublicURL = "FAMLOGIC_PUBLIC_URL"
)

// Config is the validated deployment configuration.
type Config struct {
	DataDir   string
	KeyDir    string // the separate key mount (spec OPEN-07)
	Port      int
	PublicURL string // empty when not set
}

// Load reads and validates the configuration. getenv is os.Getenv in
// production. Every problem is reported at once, in plain words.
func Load(getenv func(string) string) (Config, error) {
	var problems []string
	c := Config{Port: DefaultPort}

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

	if len(problems) > 0 {
		return Config{}, errors.New(strings.Join(problems, "\n"))
	}
	return c, nil
}
