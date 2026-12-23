// Package config is the one place the service reads its environment (ADR-0007). main calls Load once at startup
// and passes the values in; forbidigo keeps os.Getenv and friends out of every other service package.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
)

// Config is the core service's settings, read once at startup.
type Config struct {
	// Port is the TCP port the HTTP server listens on (PORT, default 8080).
	Port int
	// Host is the interface the server listens on (HOST). Empty in Kubernetes, so the server listens on every
	// interface; local dev sets 127.0.0.1 (task run), so it's localhost-only and Windows Firewall doesn't prompt.
	Host string
	// DatabaseURL is the Postgres connection string (DATABASE_URL, required). main parses it with pgxpool, so this
	// package stays free of the database driver (ADR-0006 §3).
	DatabaseURL string
	// AuthIssuer is the identity provider's issuer URL, which every access token must name (AUTH_ISSUER, required;
	// ADR-0010).
	AuthIssuer string
	// AuthAudience is the audience every access token must name (AUTH_AUDIENCE, required).
	AuthAudience string
	// AuthJWKSURL is where the public keys that check the tokens are (AUTH_JWKS_URL, required). It is separate from the
	// issuer because a cluster can reach Keycloak at an internal address, while the issuer is its public one.
	AuthJWKSURL string
	// LogLevel is the lowest level written to the log (LOG_LEVEL: debug, info, warn or error; default info).
	LogLevel slog.Level
}

// Load reads the settings from the environment. Its error names every missing or invalid setting, not just the first.
func Load() (Config, error) {
	return parse(os.LookupEnv)
}

// parse reads the settings through lookup, so tests can pass a fake environment.
func parse(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{Port: 8080, LogLevel: slog.LevelInfo}
	var errs []error

	if value, ok := lookup("PORT"); ok {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			errs = append(errs, fmt.Errorf("PORT %q is not a port number from 1 to 65535", value))
		}
		cfg.Port = port
	}
	cfg.Host, _ = lookup("HOST")
	if cfg.DatabaseURL, _ = lookup("DATABASE_URL"); cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	cfg.AuthIssuer = requireURL(lookup, "AUTH_ISSUER", &errs)
	if cfg.AuthAudience, _ = lookup("AUTH_AUDIENCE"); cfg.AuthAudience == "" {
		errs = append(errs, errors.New("AUTH_AUDIENCE is required"))
	}
	cfg.AuthJWKSURL = requireURL(lookup, "AUTH_JWKS_URL", &errs)
	if value, ok := lookup("LOG_LEVEL"); ok {
		if err := cfg.LogLevel.UnmarshalText([]byte(value)); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL %q is not one of debug, info, warn or error", value))
		}
	}
	return cfg, errors.Join(errs...)
}

// requireURL reads the setting called name, adding to errs if it is missing or isn't an http or https URL.
func requireURL(lookup func(string) (string, bool), name string, errs *[]error) string {
	value, _ := lookup(name)
	if value == "" {
		*errs = append(*errs, fmt.Errorf("%s is required", name))
		return ""
	}
	if parsed, err := url.Parse(value); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		*errs = append(*errs, fmt.Errorf("%s %q is not an http or https URL", name, value))
	}
	return value
}
