package statistics

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	callbackName = regexp.MustCompile(`^[a-zA-Z_$][a-zA-Z_$0-9]*(\.[a-zA-Z_$][a-zA-Z_$0-9]*)*$`)
	crawler      = regexp.MustCompile(`(?i)googlebot|bingbot|yandex|baiduspider|360Spider|Sogou Spider|Bytespider|twitterbot|facebookexternalhit|rogerbot|linkedinbot|embedly|quora link preview|showyoubot|outbrain|pinterest/0\.|pinterestbot|slackbot|vkShare|W3C_Validator|whatsapp`)
)

func clientIP(r *http.Request, behindProxy bool) netip.Addr {
	if behindProxy {
		// The last proxy must overwrite X-Forwarded-For or append its peer.
		if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
			last := values[len(values)-1]
			raw := strings.TrimSpace(last[strings.LastIndexByte(last, ',')+1:])
			if ip, err := netip.ParseAddr(raw); err == nil && ip.Zone() == "" {
				return ip.Unmap()
			}
		}
	}
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	return remote.Addr().WithZone("").Unmap()
}

func (s *Store) RegisterRoutes(mux *http.ServeMux, behindProxy bool) {
	mux.HandleFunc("GET /qiezi/api/application/visit", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fail := func(message string) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": message})
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			fail("系统异常，请稍后重试")
			return
		}
		callback, key, path := q.Get("callBack"), q.Get("key"), q.Get("path")
		switch {
		case strings.TrimSpace(callback) == "":
			fail("visit.callBack: 回调函数不能为空")
			return
		case strings.TrimSpace(key) == "":
			fail("visit.key: key不能为空")
			return
		case strings.TrimSpace(path) == "":
			fail("visit.path: path不能为空")
			return
		case !callbackName.MatchString(callback) || !utf8.ValidString(path) || strings.ContainsRune(path, 0):
			fail("系统异常，请稍后重试")
			return
		}
		notAdd := false
		switch strings.ToLower(strings.TrimSpace(q.Get("notAdd"))) {
		case "true", "on", "yes", "1":
			notAdd = true
		case "", "false", "off", "no", "0", "undefined":
			// The 1.0 SDK interpolates undefined when CONFIG omits ignore_local.
		default:
			fail("系统异常，请稍后重试")
			return
		}
		if crawler.MatchString(r.UserAgent()) {
			return
		}
		notAdd = notAdd || r.Method == http.MethodHead
		ip := clientIP(r, behindProxy)
		if !notAdd && !ip.IsValid() {
			fail("系统异常，请稍后重试")
			return
		}
		result, ok := s.Visit(key, path, ip, notAdd)
		if !ok {
			fail("key无效:" + key)
			return
		}
		data, _ := json.Marshal(result)
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprintf(w, "try{%s(%s);}catch(e){console.error(e);console.log(%s)}", callback, data, data)
	})
}
