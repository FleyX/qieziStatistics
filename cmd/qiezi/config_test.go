package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "private")
	t.Setenv("SITE_SECRET", "private")
	t.Setenv("SITE_KEY", "blog-1")
	cfg, err := readPublicConfig(false)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	cfg.serve(w, httptest.NewRequest("GET", "/qiezi/api/config", nil))
	if strings.TrimSpace(w.Body.String()) != `{"registrationEnabled":false,"siteKey":"blog-1"}` || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("unexpected public configuration")
	}
	t.Setenv("SITE_KEY", "a&path=/")
	if _, err := readPublicConfig(true); err == nil {
		t.Fatal("accepted invalid key")
	}
	t.Setenv("SITE_KEY", "")
	if cfg, err := readPublicConfig(true); err != nil || cfg != (publicConfig{RegistrationEnabled: true}) {
		t.Fatal("unexpected defaults")
	}
}
