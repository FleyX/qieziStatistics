package sites

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"
)

func (h *handler) download(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	q := r.URL.Query()
	credentials := Credentials{Key: q.Get("key"), Secret: q.Get("secret")}
	id, err := siteID(ctx, h.db, credentials)
	if errors.Is(err, pgx.ErrNoRows) {
		respond(w, result{Message: "key,secret不存在"})
		return
	}
	// Only authenticated requests may trigger a batch write. Flush before
	// acquiring a snapshot so even a single-connection pool can make progress.
	if err != nil || h.store.Flush(ctx) != nil {
		respond(w, result{Message: systemError})
		return
	}
	book := excelize.NewFile()
	defer book.Close()
	var name string
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, h.db, opts, func(tx pgx.Tx) error {
		return writeReport(ctx, tx, book, id, &name)
	})
	if err != nil {
		respond(w, result{Message: systemError})
		return
	}
	data, err := book.WriteToBuffer()
	if err != nil {
		respond(w, result{Message: systemError})
		return
	}
	filename := strings.ReplaceAll(url.QueryEscape(name+"-站点导出数据"), "+", "%20")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment;filename*=utf-8''"+filename+".xlsx")
	w.Write(data.Bytes())
}

func writeReport(ctx context.Context, tx pgx.Tx, book *excelize.File, id int64, name *string) error {
	var host string
	var pv, uv int64
	if err := tx.QueryRow(ctx, "SELECT name, host, pv, uv FROM sites WHERE id=$1", id).Scan(name, &host, &pv, &uv); err != nil {
		return err
	}
	const site = "站点数据"
	if err := book.SetSheetName("Sheet1", site); err != nil {
		return err
	}
	if err := book.SetSheetRow(site, "A1", &[]any{"站点名称", "站点地址", "PV", "UV"}); err != nil {
		return err
	}
	if err := book.SetSheetRow(site, "A2", &[]any{*name, host, pv, uv}); err != nil {
		return err
	}
	for _, sheet := range []struct{ title, label, query string }{
		{"站点日数据", "日期", "SELECT to_char(day,'YYYY-MM-DD'), pv, uv FROM site_daily WHERE site_id=$1 ORDER BY day"},
		{"页面数据", "页面路径", "SELECT path, pv, uv FROM pages WHERE site_id=$1 ORDER BY id"},
	} {
		if _, err := book.NewSheet(sheet.title); err != nil {
			return err
		}
		stream, err := book.NewStreamWriter(sheet.title)
		if err != nil {
			return err
		}
		if err := stream.SetRow("A1", []any{sheet.label, "PV", "UV"}); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, sheet.query, id)
		if err != nil {
			return err
		}
		var label string
		row := 1
		_, err = pgx.ForEachRow(rows, []any{&label, &pv, &uv}, func() error {
			row++
			return stream.SetRow("A"+strconv.Itoa(row), []any{label, pv, uv})
		})
		if err != nil {
			return err
		}
		if err := stream.Flush(); err != nil {
			return err
		}
	}
	return nil
}
