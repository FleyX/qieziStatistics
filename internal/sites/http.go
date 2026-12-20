package sites

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"qiezi/internal/statistics"
)

const systemError = "系统异常，请稍后重试"

type Credentials struct {
	Key    string `json:"key"`
	Secret string `json:"secret"`
}

type handler struct {
	db      *pgxpool.Pool
	enabled bool
	codes   captchas
	store   *statistics.Store
}

func RegisterRoutes(mux *http.ServeMux, db *pgxpool.Pool, enabled bool, store *statistics.Store) {
	newHandler(db, enabled, store).routes(mux)
}

func newHandler(db *pgxpool.Pool, enabled bool, store *statistics.Store) *handler {
	return &handler{
		db:      db,
		store:   store,
		enabled: enabled,
		codes:   captchas{now: time.Now, expires: make(map[string]time.Time)},
	}
}

func (h *handler) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /qiezi/api/captcha/sign", h.captcha)
	mux.HandleFunc("POST /qiezi/api/application/sign", h.sign)
	mux.HandleFunc("POST /qiezi/api/application/check", h.check)
	mux.HandleFunc("GET /qiezi/api/application/download", h.download)
}

type result struct {
	Code    int    `json:"code"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data,omitempty"`
}

func respond(w http.ResponseWriter, body result) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(body)
}

func readBody(w http.ResponseWriter, r *http.Request, body any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	return dec.Decode(body) == nil && dec.Decode(new(any)) == io.EOF
}

func (h *handler) captcha(w http.ResponseWriter, r *http.Request) {
	data, err := h.codes.issue()
	if err != nil {
		respond(w, result{Message: systemError})
		return
	}
	respond(w, result{Code: 1, Data: data})
}

func token() string {
	var buf [16]byte
	rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

func (h *handler) sign(w http.ResponseWriter, r *http.Request) {
	if !h.enabled {
		respond(w, result{Message: "注册已关闭"})
		return
	}
	var body *struct {
		Name string `json:"name"`
		Host string `json:"host"`
		Code string `json:"code"`
	}
	if !readBody(w, r, &body) || body == nil {
		respond(w, result{Message: systemError})
		return
	}
	if !h.codes.consume(body.Code) {
		respond(w, result{Message: "验证码错误"})
		return
	}
	if strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.Host) == "" {
		respond(w, result{Message: systemError})
		return
	}
	credentials := Credentials{Key: token(), Secret: token()}
	var id int64
	err := h.db.QueryRow(r.Context(), "INSERT INTO sites(key, secret, name, host) VALUES ($1,$2,$3,$4) RETURNING id",
		credentials.Key, credentials.Secret, body.Name, body.Host).Scan(&id)
	if err != nil {
		respond(w, result{Message: systemError})
		return
	}
	h.store.AddSite(credentials.Key, id)
	respond(w, result{Code: 1, Data: credentials})
}

func (h *handler) check(w http.ResponseWriter, r *http.Request) {
	var body *Credentials
	if !readBody(w, r, &body) || body == nil {
		respond(w, result{Message: systemError})
		return
	}
	if strings.TrimSpace(body.Key) == "" {
		respond(w, result{Message: "key不能为空"})
		return
	}
	if strings.TrimSpace(body.Secret) == "" {
		respond(w, result{Message: "secret不能为空"})
		return
	}
	ok, err := Check(r.Context(), h.db, *body)
	if err != nil {
		respond(w, result{Message: systemError})
		return
	}
	respond(w, result{Code: 1, Data: ok})
}

func Check(ctx context.Context, db *pgxpool.Pool, credentials Credentials) (bool, error) {
	_, err := siteID(ctx, db, credentials)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func siteID(ctx context.Context, db *pgxpool.Pool, credentials Credentials) (int64, error) {
	if strings.TrimSpace(credentials.Key) == "" || strings.TrimSpace(credentials.Secret) == "" {
		return 0, pgx.ErrNoRows
	}
	var id int64
	err := db.QueryRow(ctx, `SELECT id FROM sites WHERE lower(key)=lower($1) AND lower(secret)=lower($2)`,
		credentials.Key, credentials.Secret).Scan(&id)
	return id, err
}
