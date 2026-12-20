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

type TrustedProxies []netip.Prefix

func ParseProxies(value string) (TrustedProxies, error) {
	var proxies TrustedProxies
	if value == "" {
		return nil, nil
	}
	for part := range strings.SplitSeq(value, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(part))
		if err != nil {
			return nil, err
		}
		proxies = append(proxies, prefix)
	}
	return proxies, nil
}

func (p TrustedProxies) contains(ip netip.Addr) bool {
	for _, prefix := range p {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func (p TrustedProxies) clientIP(r *http.Request) netip.Addr {
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	peer := remote.Addr().WithZone("").Unmap()
	if !p.contains(peer) {
		return peer
	}
	forwarded := r.Header.Values("X-Forwarded-For")
	if len(forwarded) == 0 {
		if ip, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil && ip.Zone() == "" {
			return ip.Unmap()
		}
		return peer
	}
	// Walk from the nearest proxy and stop before any client-supplied prefix.
	chain := strings.Split(strings.Join(forwarded, ","), ",")
	for i := len(chain) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
		if err != nil || ip.Zone() != "" {
			break
		}
		peer = ip.Unmap()
		if !p.contains(peer) {
			break
		}
	}
	return peer
}

func (s *Store) RegisterRoutes(mux *http.ServeMux, proxies TrustedProxies) {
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
		ip := proxies.clientIP(r)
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
