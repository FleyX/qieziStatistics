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
	t.Setenv("PUBLIC_URL", "https://stats.example.org:8443/")
	cfg, err := readPublicConfig(false)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	cfg.serve(w, httptest.NewRequest("GET", "/qiezi/api/config", nil))
	if strings.TrimSpace(w.Body.String()) != `{"registrationEnabled":false,"publicUrl":"https://stats.example.org:8443","siteKey":"blog-1"}` || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("unexpected public configuration")
	}
	for _, v := range []string{"https://user:pass@host", "https://host?secret=private", "https://host/path", "https://host#secret", "javascript:alert(1)", "//host"} {
		t.Setenv("PUBLIC_URL", v)
		if _, err := readPublicConfig(true); err == nil {
			t.Fatalf("accepted %s", v)
		}
	}
	t.Setenv("PUBLIC_URL", "")
	t.Setenv("SITE_KEY", "a&path=/")
	if _, err := readPublicConfig(true); err == nil {
		t.Fatal("accepted invalid key")
	}
	t.Setenv("SITE_KEY", "")
	if cfg, err := readPublicConfig(true); err != nil || cfg != (publicConfig{RegistrationEnabled: true}) {
		t.Fatal("unexpected defaults")
	}
}
