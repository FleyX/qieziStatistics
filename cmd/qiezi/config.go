package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"regexp"
	"strings"
)

// Only these public settings are sent to browsers. Management requests stay same-origin.
type publicConfig struct {
	RegistrationEnabled bool   `json:"registrationEnabled"`
	SiteKey             string `json:"siteKey"`
}

func readPublicConfig(enabled bool) (publicConfig, error) {
	cfg := publicConfig{
		RegistrationEnabled: enabled,
		SiteKey:             strings.TrimSpace(os.Getenv("SITE_KEY")),
	}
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
