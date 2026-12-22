package sdk

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"qiezi/internal/database"
	"qiezi/internal/statistics"
	"qiezi/internal/testdb"
)

// Digests from the original qiezi_front/public assets, independent of future UI builds.
func TestLegacyScripts(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux)
	for file, digest := range map[string]string{
		"qiezi_statistic.js":     "3f83f550793131ef5f879df677f1e7dfd7ff1893d0ea24bf8d0f4dd2f857ba02",
		"qiezi_statistic.min.js": "af891685c89450de56932a2e551a9a5e2ae71e2564679b62cd875895485a11ba",
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/qiezijs/1.0/"+file, nil))
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "javascript") || fmt.Sprintf("%x", sha256.Sum256(w.Body.Bytes())) != digest {
			t.Fatalf("changed SDK response: %s %d %v", file, w.Code, w.Header())
		}
	}
}

func TestLegacyBrowser(t *testing.T) {
	if os.Getenv("QIEZI_BROWSER_TEST") != "1" {
		t.Skip("set QIEZI_BROWSER_TEST=1 with Playwright and Chromium installed")
	}
	db := testdb.Open(t)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	store, err := statistics.Restore(ctx, db, time.UTC, func() time.Time { return time.Unix(0, 0) })
	if err != nil {
		t.Fatal(err)
	}
	store.AddSite("test", 1)
	mux := http.NewServeMux()
	RegisterRoutes(mux)
	store.RegisterRoutes(mux, false)
	server := httptest.NewServer(mux)
	defer server.Close()
	cmd := exec.CommandContext(ctx, "node", "testdata/browser.cjs", server.URL)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("browser: %v\n%s", err, output)
	}
}
