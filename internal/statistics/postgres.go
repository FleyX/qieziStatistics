package statistics

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Restore(ctx context.Context, db *pgxpool.Pool, zone *time.Location, now func() time.Time) (*Store, error) {
	s := &Store{
		db: db, zone: zone, now: now, sites: make(map[string]*site),
		pending: &batch{deltas: make(map[daily]counts)},
	}
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Wait for any outstanding COMMIT from the previous process.
		if _, err := tx.Exec(ctx, "SELECT batch FROM statistics_checkpoint FOR UPDATE"); err != nil {
			return err
		}
		s.rollDay()
		byID := make(map[int64]*site)
		rows, err := tx.Query(ctx, "SELECT id, lower(key), pv, uv FROM sites")
		if err != nil {
			return err
		}
		var id, siteID int64
		var key, path string
		var c counts
		_, err = pgx.ForEachRow(rows, []any{&id, &key, &c.pv, &c.uv}, func() error {
			st := &site{id: id, counts: c, pages: make(map[string]*page)}
			s.sites[key] = st
			byID[id] = st
			return nil
		})
		if err != nil {
			return err
		}

		rows, err = tx.Query(ctx, "SELECT id, site_id, path, pv, uv FROM pages")
		if err != nil {
			return err
		}
		_, err = pgx.ForEachRow(rows, []any{&id, &siteID, &path, &c.pv, &c.uv}, func() error {
			st := byID[siteID]
			if st.pages[path] != nil {
				return fmt.Errorf("duplicate page for site %d: %q", siteID, path)
			}
			st.pages[path] = &page{id: id, counts: c}
			s.lastPage = max(s.lastPage, id)
			return nil
		})
		if err != nil {
			return err
		}

		rows, err = tx.Query(ctx, `SELECT p.site_id, v.page_id, v.ip
            FROM page_visitors v JOIN pages p ON p.id=v.page_id WHERE v.day=$1`, s.pending.day)
		if err != nil {
			return err
		}
		var ip netip.Addr
		_, err = pgx.ForEachRow(rows, []any{&siteID, &id, &ip}, func() error {
			s.seen[visitor{target{siteID, id}, ip}] = struct{}{}
			s.seen[visitor{target{siteID: siteID}, ip}] = struct{}{}
			return nil
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Flush commits at least the visits completed before the call. An exporter
// can then read all its sheets in one repeatable-read transaction.
func (s *Store) Flush(ctx context.Context) error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()

	// Never let a later batch overtake an unacknowledged one.
	if s.retry != nil {
		if err := s.save(ctx, s.retry); err != nil {
			return err
		}
		s.cleaned = s.retry.day
		s.retry = nil
	}

	s.mu.Lock()
	s.rollDay()
	b := s.pending
	if len(b.deltas) == 0 && b.day == s.cleaned {
		s.mu.Unlock()
		return nil
	}
	s.pending = &batch{day: b.day, deltas: make(map[daily]counts)}
	s.mu.Unlock()

	b.token = rand.Text()
	if err := s.save(ctx, b); err != nil {
		s.retry = b
		return err
	}
	s.cleaned = b.day
	return nil
}

func (s *Store) save(ctx context.Context, b *batch) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Replaying the same token after a lost COMMIT response is a no-op.
		tag, err := tx.Exec(ctx, "UPDATE statistics_checkpoint SET batch=$1 WHERE batch<>$1", b.token)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		var queries pgx.Batch
		for _, p := range b.pages {
			queries.Queue("INSERT INTO pages(id,site_id,path) VALUES($1,$2,$3)", p.pageID, p.siteID, p.path)
		}
		for d, c := range b.deltas {
			if d.pageID == 0 {
				queries.Queue("UPDATE sites SET pv=pv+$2,uv=uv+$3 WHERE id=$1", d.siteID, c.pv, c.uv)
				queries.Queue(`INSERT INTO site_daily(site_id,day,pv,uv) VALUES($1,$2,$3,$4)
                    ON CONFLICT (site_id,day) DO UPDATE SET pv=site_daily.pv+excluded.pv, uv=site_daily.uv+excluded.uv`, d.siteID, d.day, c.pv, c.uv)
			} else {
				queries.Queue("UPDATE pages SET pv=pv+$2,uv=uv+$3 WHERE id=$1", d.pageID, c.pv, c.uv)
				queries.Queue(`INSERT INTO page_daily(page_id,day,pv,uv) VALUES($1,$2,$3,$4)
                    ON CONFLICT (page_id,day) DO UPDATE SET pv=page_daily.pv+excluded.pv, uv=page_daily.uv+excluded.uv`, d.pageID, d.day, c.pv, c.uv)
			}
		}
		if b.day != s.cleaned {
			queries.Queue("DELETE FROM page_visitors WHERE day < $1", b.day)
		}
		if err := tx.SendBatch(ctx, &queries).Close(); err != nil {
			return err
		}
		if len(b.visitors) == 0 {
			return nil
		}
		day, err := time.Parse(time.DateOnly, b.day)
		if err != nil {
			return err
		}
		_, err = tx.CopyFrom(ctx, pgx.Identifier{"page_visitors"}, []string{"day", "page_id", "ip"},
			pgx.CopyFromSlice(len(b.visitors), func(i int) ([]any, error) {
				v := b.visitors[i]
				return []any{day, v.pageID, v.ip}, nil
			}))
		return err
	})
}
