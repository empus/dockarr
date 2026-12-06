// Package config loads dockarr's runtime configuration from the environment.
package config

import (
	"os"
	"path/filepath"
	"strings"
)

// Config holds runtime settings. All fields come from DOCKARR_* env vars.
type Config struct {
	Addr          string // HTTP listen address
	ConfigDir     string // where dockarr.db and generated files live
	HostDir       string // ConfigDir as the Docker host sees it (for bind mounts in the stack)
	URL           string // origin users open dockarr at; enables passkeys
	TLSCert       string // PEM certificate file; with TLSKey, serve HTTPS
	TLSKey        string // PEM private key file
	SecureCookies bool   // set when served over HTTPS
	DatabaseURL   string // empty means SQLite in ConfigDir
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	c := Config{
		Addr:        env("DOCKARR_ADDR", ":8484"),
		ConfigDir:   env("DOCKARR_CONFIG_DIR", "/config"),
		URL:         strings.TrimSuffix(os.Getenv("DOCKARR_URL"), "/"),
		TLSCert:     os.Getenv("DOCKARR_TLS_CERT"),
		TLSKey:      os.Getenv("DOCKARR_TLS_KEY"),
		DatabaseURL: os.Getenv("DOCKARR_DATABASE_URL"),
	}
	c.HostDir = env("DOCKARR_HOST_DIR", c.ConfigDir)
	secure := "false"
	if c.TLS() || strings.HasPrefix(c.URL, "https://") {
		secure = "true"
	}
	c.SecureCookies = env("DOCKARR_SECURE_COOKIES", secure) == "true"
	return c
}

// TLS reports whether dockarr serves HTTPS itself.
func (c Config) TLS() bool { return c.TLSCert != "" && c.TLSKey != "" }

// DBPath is the SQLite database location.
func (c Config) DBPath() string { return filepath.Join(c.ConfigDir, "dockarr.db") }

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
