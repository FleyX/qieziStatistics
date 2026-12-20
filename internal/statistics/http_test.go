package statistics

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLegacyVisit(t *testing.T) {
	store, db := fixture(t, "Asia/Shanghai", time.Now)
	mux := http.NewServeMux()
	store.RegisterRoutes(mux, nil)
	const callback = "qieziStatisticHtmlCallBack"
	const query = "callBack=" + callback + "&key=abc&path=%2Fpost"
	request := func(q, agent string) string {
		t.Helper()
		r := httptest.NewRequest("GET", "/qiezi/api/application/visit?"+q, nil)
		r.Header.Set("User-Agent", agent)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		body := strings.TrimSpace(w.Body.String())
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status %d headers %v", w.Code, w.Header())
		}
		if strings.HasPrefix(body, "try{") && w.Header().Get("Content-Type") != "text/javascript" {
			t.Fatal(w.Header())
		}
		return body
	}
	expect := func(q, want string) {
		t.Helper()
		if got := request(q, "Mozilla/5.0"); got != want {
			t.Fatalf("%s: got %q want %q", q, got, want)
		}
	}
	for _, bot := range []string{"Googlebot/2.1", "BaiDuSpider", "Sogou Spider", "Bytespider", "W3C_Validator"} {
		if body := request(query, bot); body != "" {
			t.Fatalf("%s: %s", bot, body)
		}
	}
	expect("callBack=cb&key=wrong&path=/", `{"code":0,"message":"key无效:wrong"}`)
	expect("callBack=cb&key=abc", `{"code":0,"message":"visit.path: path不能为空"}`)
	const invalid = `{"code":0,"message":"系统异常，请稍后重试"}`
	expect("callBack=cb();evil&key=abc&path=/", invalid)
	expect("callBack=cb%28%29&key=abc&path=/", invalid)
	expect(query+"%00", invalid)
	expect(query+"%ff", invalid)
	expect(query+"&notAdd=maybe", invalid)
	jsonp := func(data string) string {
		return fmt.Sprintf("try{%s(%s);}catch(e){console.error(e);console.log(%s)}", callback, data, data)
	}
	expect(query+"&notAdd=true", jsonp(`{"totalPv":0,"totalUv":0,"pagePv":0,"pageUv":0}`))
	first := jsonp(`{"totalPv":1,"totalUv":1,"pagePv":1,"pageUv":1}`)
	expect(query+"%3Fq%3D1%23section&notAdd=false", first)
	expect(query+"&notAdd=1", first)
	expect(query+"2&notAdd=true", jsonp(`{"totalPv":1,"totalUv":1,"pagePv":0,"pageUv":0}`))
	expect(query+"&notAdd=undefined", jsonp(`{"totalPv":2,"totalUv":1,"pagePv":2,"pageUv":1}`))
	expect(query, jsonp(`{"totalPv":3,"totalUv":1,"pagePv":3,"pageUv":1}`))
	flush(t, store)
	checkSQL(t, db, "SELECT count(*)=1 AND min(path)='/post' FROM pages")
}

func TestTrustedProxies(t *testing.T) {
	proxies, err := ParseProxies("10.0.0.0/8, 2001:db8::/32")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ peer, forwarded, real, want string }{
		{"192.0.2.1:80", "1.2.3.4", "2.3.4.5", "192.0.2.1"},
		{"10.0.0.2:80", "1.2.3.4, 192.0.2.1, 10.0.0.1", "2.3.4.5", "192.0.2.1"},
		{"10.0.0.2:80", "1.2.3.4, garbage", "2.3.4.5", "10.0.0.2"},
		{"[2001:db8::2]:80", "", "::ffff:192.0.2.1", "192.0.2.1"},
		{"10.0.0.2:80", "", "garbage", "10.0.0.2"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.peer
		if tc.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tc.forwarded)
		}
		r.Header.Set("X-Real-IP", tc.real)
		if got := proxies.clientIP(r).String(); got != tc.want {
			t.Errorf("%+v: got %s", tc, got)
		}
	}
}
