package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"

	"qiezi/internal/sdk"
	"qiezi/internal/sites"
	"qiezi/internal/statistics"
)

const (
	oldKey    = "aBCdef0123456789abcdef0123456789"
	oldSecret = "fEDcba9876543210fedcba9876543210"
)

func checkService(t *testing.T, db *pgxpool.Pool) {
	ctx := t.Context()
	now := func() time.Time { return time.Date(2024, 2, 29, 12, 0, 0, 0, time.UTC) }
	start := func() *http.ServeMux {
		store, err := statistics.Restore(ctx, db, time.UTC, now)
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		sites.RegisterRoutes(mux, db, false, store)
		store.RegisterRoutes(mux, false)
		sdk.RegisterRoutes(mux)
		return mux
	}
	mux := start()
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/qiezi/api/application/"+path, strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("unexpected status %d", w.Code)
		}
		return w
	}
	check := request("POST", "check", fmt.Sprintf(`{"key":"%s","secret":"%s"}`, strings.ToUpper(oldKey), strings.ToLower(oldSecret)))
	if !strings.Contains(check.Body.String(), `"data":true`) {
		t.Fatal(check.Body)
	}
	download := "download?key=" + oldKey + "&secret="
	if !strings.Contains(request("GET", download+"wrong", "").Body.String(), `"code":0`) {
		t.Fatal("wrong secret accepted")
	}
	export := func(pv, uv, todayPV, todayUV, pagePV, pageUV string) {
		t.Helper()
		book, err := excelize.OpenReader(request("GET", download+oldSecret, "").Body)
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		for sheet, want := range map[string][][]string{
			"站点数据":  {{"茄子🍆", "example.org", pv, uv}},
			"站点日数据": {{"2024-02-28", "7", "3"}, {"2024-02-29", todayPV, todayUV}},
			"页面数据":  {{"/a", pagePV, pageUV}, {"/b", "4", "2"}},
		} {
			rows, err := book.GetRows(sheet)
			if err != nil || len(rows) == 0 || !reflect.DeepEqual(rows[1:], want) {
				t.Fatalf("%s: %v %v", sheet, rows, err)
			}
		}
	}
	visit := func(path string, readonly bool, pv, uv, pagePV, pageUV int) {
		t.Helper()
		url := fmt.Sprintf("visit?key=%s&path=%s&callBack=qieziStatisticHtmlCallBack&notAdd=%t", oldKey, path, readonly)
		got := request("GET", url, "").Body.String()
		want := fmt.Sprintf(`qieziStatisticHtmlCallBack({"totalPv":%d,"totalUv":%d,"pagePv":%d,"pageUv":%d})`, pv, uv, pagePV, pageUV)
		if !strings.Contains(got, want) {
			t.Fatalf("got %s want %s", got, want)
		}
	}
	visit("/a", true, 12, 6, 8, 5)
	export("12", "6", "5", "3", "8", "5")
	visit("/a", false, 13, 7, 9, 6)
	visit("/a", false, 14, 7, 10, 6)
	export("14", "7", "7", "4", "10", "6")
	var pv, uv int
	if err := db.QueryRow(ctx, "SELECT pv,uv FROM page_daily WHERE page_id=42 AND day='2024-02-29'").Scan(&pv, &uv); err != nil || pv != 6 || uv != 4 {
		t.Fatalf("page daily %d %d: %v", pv, uv, err)
	}
	mux = start()
	visit("/a", false, 15, 7, 11, 6)
	export("15", "7", "8", "4", "11", "6")
	var id int
	if err := db.QueryRow(ctx, "INSERT INTO sites(key,secret,name,host) VALUES('new','new','new','example.org') RETURNING id").Scan(&id); err != nil || id != 33 {
		t.Fatalf("next site %d: %v", id, err)
	}
	visit("/new", false, 16, 7, 1, 1)
	book, err := excelize.OpenReader(request("GET", download+oldSecret, "").Body)
	if err != nil {
		t.Fatal(err)
	}
	book.Close()
	if err := db.QueryRow(ctx, "SELECT id FROM pages WHERE site_id=7 AND path='/new'").Scan(&id); err != nil || id != 74 {
		t.Fatalf("next page %d: %v", id, err)
	}

	if os.Getenv("QIEZI_BROWSER_TEST") == "1" {
		server := httptest.NewServer(mux)
		defer server.Close()
		timeout, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(timeout, "node", "../../internal/sdk/testdata/browser.cjs", server.URL, `{"pv":9,"uv":4,"qiezi_statistic.js":5,"qiezi_statistic.min.js":4}`)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("browser: %v\n%s", err, output)
		}
	}
}
