// Package statistics aggregates visits for a single running instance.
package statistics

import (
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Result struct {
	TotalPV int64 `json:"totalPv"`
	TotalUV int64 `json:"totalUv"`
	PagePV  int64 `json:"pagePv"`
	PageUV  int64 `json:"pageUv"`
}

type counts struct{ pv, uv int64 }

type site struct {
	id int64
	counts
	pages map[string]*page
}

type page struct {
	id int64
	counts
}

// A zero page ID denotes the site itself.
type target struct{ siteID, pageID int64 }
type visitor struct {
	target
	ip netip.Addr
}
type daily struct {
	target
	day string
}

type newPage struct {
	target
	path string
}

type batch struct {
	token    string
	day      string
	pages    []newPage
	deltas   map[daily]counts
	visitors []visitor
}

type Store struct {
	db   *pgxpool.Pool
	zone *time.Location
	now  func() time.Time

	mu       sync.Mutex
	sites    map[string]*site
	lastPage int64
	seen     map[visitor]struct{}
	pending  *batch

	flushMu sync.Mutex
	retry   *batch
	cleaned string
}

func (s *Store) AddSite(key string, id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sites[strings.ToLower(key)] = &site{id: id, pages: make(map[string]*page)}
}

func (s *Store) rollDay() {
	day := s.now().In(s.zone).Format(time.DateOnly)
	if day != s.pending.day {
		s.seen = make(map[visitor]struct{})
		s.pending.day = day
		// Keep all daily deltas, but only today's IPs are needed on restart.
		s.pending.visitors = nil
	}
}

// Pathname returns the page identifier used for visits and historical imports.
func Pathname(path string) string {
	if strings.Contains(path, "://") {
		if u, err := url.Parse(path); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			path = u.EscapedPath()
		}
	}
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if path == "" {
		return "/"
	}
	return path
}

// Visit linearizes day selection, both UV decisions and the returned totals.
func (s *Store) Visit(key, path string, ip netip.Addr, notAdd bool) (Result, bool) {
	path = Pathname(path)
	key = strings.ToLower(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	site := s.sites[key]
	if site == nil {
		return Result{}, false
	}
	p := site.pages[path]
	if !notAdd {
		s.rollDay()
		if p == nil {
			s.lastPage++
			p = &page{id: s.lastPage}
			path = strings.Clone(path)
			site.pages[path] = p
			s.pending.pages = append(s.pending.pages, newPage{target{site.id, p.id}, path})
		}
		ip = ip.Unmap()
		s.increment(target{siteID: site.id}, &site.counts, ip)
		s.increment(target{site.id, p.id}, &p.counts, ip)
	}
	result := Result{TotalPV: site.pv, TotalUV: site.uv}
	if p != nil {
		result.PagePV, result.PageUV = p.pv, p.uv
	}
	return result, true
}

func (s *Store) increment(t target, total *counts, ip netip.Addr) {
	key := daily{t, s.pending.day}
	delta := s.pending.deltas[key]
	total.pv++
	delta.pv++
	v := visitor{t, ip}
	if _, ok := s.seen[v]; !ok {
		s.seen[v] = struct{}{}
		total.uv++
		delta.uv++
		if t.pageID != 0 {
			s.pending.visitors = append(s.pending.visitors, v)
		}
	}
	s.pending.deltas[key] = delta
}
