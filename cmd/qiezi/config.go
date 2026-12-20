package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// Only these public settings are sent to browsers. Management requests stay same-origin.
type publicConfig struct {
	RegistrationEnabled bool   `json:"registrationEnabled"`
	PublicURL           string `json:"publicUrl"`
	SiteKey             string `json:"siteKey"`
}

func readPublicConfig(enabled bool) (publicConfig, error) {
	cfg := publicConfig{
		RegistrationEnabled: enabled,
		PublicURL:           strings.TrimSpace(os.Getenv("PUBLIC_URL")),
		SiteKey:             strings.TrimSpace(os.Getenv("SITE_KEY")),
	}
	if cfg.PublicURL != "" {
		u, err := url.Parse(cfg.PublicURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
			u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") ||
			strings.ContainsAny(cfg.PublicURL, "?#") {
			return publicConfig{}, errors.New("PUBLIC_URL must be an HTTP(S) origin without credentials, path, query or fragment")
		}
		cfg.PublicURL = u.Scheme + "://" + u.Host
	}
	// SDK 1.0 interpolates this identifier directly into a query string.
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]{0,32}$`).MatchString(cfg.SiteKey) {
		return publicConfig{}, errors.New("invalid SITE_KEY")
	}
	return cfg, nil
}

func (cfg publicConfig) serve(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(cfg)
}
