package sites

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"qiezi/internal/database"
	"qiezi/internal/sdk"
	"qiezi/internal/statistics"
	"qiezi/internal/testdb"
)

func TestFrontend(t *testing.T) {
	if os.Getenv("QIEZI_FRONTEND_TEST") != "1" {
		t.Skip("build qiezi_front and set QIEZI_FRONTEND_TEST=1 with Playwright and Chromium installed")
	}
	for _, width := range []string{"1260", "390"} {
		t.Run(width, func(t *testing.T) {
			db := testdb.Open(t)
			if err := database.Migrate(t.Context(), db); err != nil {
				t.Fatal(err)
			}
			now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
			store, err := statistics.Restore(t.Context(), db, time.UTC, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			// Simulate an open deployment and a closed one with a separate public SDK origin.
			serve := func(origin string) string {
				enabled := origin == ""
				mux := http.NewServeMux()
				h := newHandler(db, enabled, store)
				h.routes(mux)
				store.RegisterRoutes(mux, nil)
				sdk.RegisterRoutes(mux)
				mux.HandleFunc("GET /qiezi/api/config", func(w http.ResponseWriter, r *http.Request) {
					var key string
					if !enabled {
						if err := db.QueryRow(r.Context(), "SELECT key FROM sites").Scan(&key); err != nil {
							t.Error(err)
						}
					}
					json.NewEncoder(w).Encode(map[string]any{"publicUrl": origin, "siteKey": key, "registrationEnabled": enabled})
				})
				const dist = "../../qiezi_front/dist"
				mux.HandleFunc("GET /manage/", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, dist+"/index.html") })
				mux.Handle("GET /", http.FileServer(http.Dir(dist)))
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					mux.ServeHTTP(w, r)
					// Pass the latest answer to the local test driver only, never over HTTP.
					if r.URL.Path == "/qiezi/api/captcha/sign" {
						h.codes.mu.Lock()
						defer h.codes.mu.Unlock()
						var answer string
						for code, expiry := range h.codes.expires {
							if expiry.After(h.codes.expires[answer]) {
								answer = code
							}
						}
						if err := os.WriteFile(filepath.Join(dir, "answer"), []byte(answer), 0600); err != nil {
							t.Error(err)
						}
					}
				}))
				t.Cleanup(server.Close)
				return server.URL
			}
			open := serve("")
			closed := serve(open)
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "node", "testdata/frontend.cjs", open, closed, width, dir)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			book, err := excelize.OpenFile(filepath.Join(dir, "report.xlsx"))
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			for name, want := range map[string][][]string{
				"站点数据":  {{"测试站点", "example.org", "3", "1"}},
				"站点日数据": {{"2026-01-02", "3", "1"}},
				"页面数据":  {{"/article", "1", "1"}, {"/", "1", "1"}, {"/manage/", "1", "1"}},
			} {
				rows, err := book.GetRows(name)
				if err != nil || len(rows) < 1 || !reflect.DeepEqual(rows[1:], want) {
					t.Fatalf("%s: %v, %v", name, rows, err)
				}
			}
		})
	}
}
