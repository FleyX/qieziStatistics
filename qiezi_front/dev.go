//go:build !frontend

package frontend

import "net/http"

// Backend-only builds work without Node or dist. Vite serves the UI in development.
func RegisterRoutes(*http.ServeMux) {}
