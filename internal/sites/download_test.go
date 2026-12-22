package sites

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"qiezi/internal/database"
	"qiezi/internal/statistics"
	"qiezi/internal/testdb"
)

func TestLegacyDownload(t *testing.T) {
	db := testdb.Open(t)
	ctx := t.Context()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO sites(key,secret,name,host) VALUES
		('abc','secret','=测试 & Blog','example.org'), ('def','other','other site','example.org')`)
	now := time.Date(2026, 12, 19, 23, 59, 59, 0, time.UTC)
	store, err := statistics.Restore(ctx, db, time.UTC, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, db, false, store)
	store.RegisterRoutes(mux, false)
	const download = "application/download?"
	const auth = "key=ABC&secret=SECRET"
	const wrong = `{"code":0,"message":"key,secret不存在"}`
	checkRows := func(expected ...[][]string) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/qiezi/api/"+download+auth, nil))
		disposition, err := url.PathUnescape(w.Header().Get("Content-Disposition"))
		if err != nil || w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" ||
			w.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
			disposition != "attachment;filename*=utf-8''=测试 & Blog-站点导出数据.xlsx" {
			t.Fatalf("download: %d %v", w.Code, w.Header())
		}
		book, err := excelize.OpenReader(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		if got := book.GetSheetList(); !reflect.DeepEqual(got, []string{"站点数据", "站点日数据", "页面数据"}) {
			t.Fatal(got)
		}
		for i, sheet := range book.GetSheetList() {
			rows, err := book.GetRows(sheet)
			if err != nil || !reflect.DeepEqual(rows, expected[i]) {
				t.Fatalf("%s: got %v, want %v, err %v", sheet, rows, expected[i], err)
			}
		}
		if f, err := book.GetCellFormula("站点数据", "A2"); err != nil || f != "" {
			t.Fatalf("site name interpreted as formula: %q, %v", f, err)
		}
	}
	site := [][]string{{"站点名称", "站点地址", "PV", "UV"}, {"=测试 & Blog", "example.org", "0", "0"}}
	days := [][]string{{"日期", "PV", "UV"}}
	pages := [][]string{{"页面路径", "PV", "UV"}}
	checkRows(site, days, pages)

	visit := func(key, path string, pv, uv, pagePV, pageUV int) {
		t.Helper()
		r := httptest.NewRequest("GET", "/qiezi/api/application/visit?callBack=cb&key="+key+"&path="+url.QueryEscape(path), nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		want := fmt.Sprintf(`cb({"totalPv":%d,"totalUv":%d,"pagePv":%d,"pageUv":%d})`, pv, uv, pagePV, pageUV)
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("visit: %s, want %s", w.Body.String(), want)
		}
	}
	visit("def", "/private", 1, 1, 1, 1)
	visit("abc", "/a", 1, 1, 1, 1)
	visit("abc", "/b&c", 2, 1, 1, 1)
	now = now.Add(time.Second)
	visit("abc", "/a?query", 3, 2, 2, 2)
	for _, q := range []string{"", "key=abc", "secret=secret", "key=abc&secret=other", "key=wrong&secret=secret"} {
		if got := request(t, mux, "GET", download+q, ""); got != wrong {
			t.Fatalf("bad credentials: %s", got)
		}
	}
	var persisted int
	if err := db.QueryRow(ctx, "SELECT pv FROM sites WHERE key='abc'").Scan(&persisted); err != nil || persisted != 0 {
		t.Fatalf("unexpected early flush: %d, %v", persisted, err)
	}
	site[1][2], site[1][3] = "3", "2"
	days = append(days, []string{"2026-12-19", "2", "1"}, []string{"2026-12-20", "1", "1"})
	pages = append(pages, []string{"/a", "2", "2"}, []string{"/b&c", "1", "1"})
	checkRows(site, days, pages)
	if err := store.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	checkRows(site, days, pages)

	// A failed save must not return stale sheets. Retry the batch exactly once.
	exec("ALTER TABLE sites ADD CONSTRAINT pause_writes CHECK (pv <= 3)")
	visit("abc", "/a", 4, 2, 3, 2)
	if got := request(t, mux, "GET", download+auth, ""); got != `{"code":0,"message":"系统异常，请稍后重试"}` {
		t.Fatalf("save failure: %s", got)
	}
	exec("ALTER TABLE sites DROP CONSTRAINT pause_writes")
	visit("abc", "/a", 5, 2, 4, 2)
	site[1][2], days[2][1], pages[1][1] = "5", "3", "4"
	checkRows(site, days, pages)
}
