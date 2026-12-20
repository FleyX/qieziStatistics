package sites

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"qiezi/internal/database"
	"qiezi/internal/statistics"
	"qiezi/internal/testdb"
)

// Wire samples follow the Vue requests, Java ResultObject and Jackson NON_NULL.
func request(t *testing.T, mux http.Handler, method, path, body string) string {
	t.Helper()
	r := httptest.NewRequest(method, "/qiezi/api/"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%s %s: unexpected HTTP response %d, %v", method, path, w.Code, w.Header())
	}
	return strings.TrimSpace(w.Body.String())
}

func post(t *testing.T, mux http.Handler, path, body, want string) {
	t.Helper()
	got := request(t, mux, "POST", "application/"+path, body)
	if got != want {
		t.Fatalf("%s: got %s, want %s", path, got, want)
	}
}

func TestLegacySiteAPI(t *testing.T) {
	db := testdb.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	store, err := statistics.Restore(t.Context(), db, time.UTC, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(db, true)
	h.onRegister = store.AddSite
	h.codes.now = func() time.Time { return now }
	mux := http.NewServeMux()
	h.routes(mux)

	getCaptcha := func() (string, string) {
		t.Helper()
		raw := request(t, mux, "GET", "captcha/sign", "")
		var response struct {
			Data string `json:"data"`
		}
		if err := json.Unmarshal([]byte(raw), &response); err != nil || raw != fmt.Sprintf(`{"code":1,"data":"%s"}`, response.Data) {
			t.Fatalf("unexpected captcha response: %v", err)
		}
		data, err := base64.StdEncoding.DecodeString(response.Data)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Dx() != 200 || img.Bounds().Dy() != 100 {
			t.Fatalf("expected 200x100 PNG: %v", err)
		}
		for code := range h.codes.expires {
			if h.codes.expires[code] == now.Add(5*time.Minute) {
				return response.Data, code
			}
		}
		t.Fatal("no active captcha")
		return "", ""
	}
	const badCode = `{"code":0,"message":"验证码错误"}`
	const form = `{"name":"我的博客","host":"example.org","code":"%s"}`
	firstImage, expiredCode := getCaptcha()
	now = now.Add(time.Second)
	secondImage, _ := getCaptcha()
	if firstImage == secondImage {
		t.Fatal("refresh returned the same image")
	}
	post(t, mux, "sign", fmt.Sprintf(form, "invalid"), badCode)
	now = now.Add(5 * time.Minute)
	post(t, mux, "sign", fmt.Sprintf(form, expiredCode), badCode)

	register := func() Credentials {
		t.Helper()
		_, code := getCaptcha()
		body := fmt.Sprintf(form, code)
		got := request(t, mux, "POST", "application/sign", body)
		match := regexp.MustCompile(`^\{"code":1,"data":\{"key":"([a-f0-9]{32})","secret":"([a-f0-9]{32})"\}\}$`).FindStringSubmatch(got)
		if match == nil || match[1] == match[2] {
			t.Fatalf("unexpected registration response: %s", got)
		}
		post(t, mux, "sign", body, badCode)
		return Credentials{Key: match[1], Secret: match[2]}
	}
	first, second := register(), register()
	if got, ok := store.Visit(first.Key, "/", netip.MustParseAddr("192.0.2.1"), false); !ok || got.TotalPV != 1 {
		t.Fatalf("new key unavailable: %+v", got)
	}
	if err := store.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if first.Key == second.Key || first.Secret == second.Secret {
		t.Fatal("same-domain registrations shared credentials")
	}
	const check = `{"key":"%s","secret":"%s"}`
	const valid = `{"code":1,"data":true}`
	const invalid = `{"code":1,"data":false}`
	post(t, mux, "check", fmt.Sprintf(check, first.Key, first.Secret), valid)
	post(t, mux, "check", fmt.Sprintf(check, strings.ToUpper(first.Key), strings.ToUpper(first.Secret)), valid)
	post(t, mux, "check", fmt.Sprintf(check, second.Key, first.Secret), invalid)
	post(t, mux, "check", fmt.Sprintf(check, "unknown", second.Secret), invalid)
	post(t, mux, "check", `{"key":" ","secret":"x"}`, `{"code":0,"message":"key不能为空"}`)
	post(t, mux, "check", `{"key":"x"}`, `{"code":0,"message":"secret不能为空"}`)
	post(t, mux, "sign", `{`, `{"code":0,"message":"系统异常，请稍后重试"}`)

	h.enabled = false
	_, code := getCaptcha()
	post(t, mux, "sign", fmt.Sprintf(form, code), `{"code":0,"message":"注册已关闭"}`)
	post(t, mux, "check", fmt.Sprintf(check, second.Key, second.Secret), valid)
	var total, matches int
	err = db.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE name='我的博客' AND host='example.org') FROM sites`).Scan(&total, &matches)
	if err != nil || total != 2 || matches != 2 {
		t.Fatalf("unexpected rows: %d, matching %d, err %v", total, matches, err)
	}
}

func TestConcurrentCaptchaConsumption(t *testing.T) {
	c := captchas{now: time.Now, expires: map[string]time.Time{"ABC23": time.Now().Add(time.Minute)}}
	var wg sync.WaitGroup
	var successes atomic.Int32
	for range 32 {
		wg.Go(func() {
			if c.consume("ABC23") {
				successes.Add(1)
			}
		})
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("successful uses: %d", successes.Load())
	}
}
