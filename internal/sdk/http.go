// Package sdk serves the frozen 1.0 scripts independently of the frontend build.
package sdk

import (
	"embed"
	"net/http"
)

//go:embed qiezijs/1.0/*.js
var scripts embed.FS

func RegisterRoutes(mux *http.ServeMux) {
	files := http.FileServerFS(scripts)
	mux.Handle("GET /qiezijs/1.0/qiezi_statistic.js", files)
	mux.Handle("GET /qiezijs/1.0/qiezi_statistic.min.js", files)
}
