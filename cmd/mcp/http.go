package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"subtrackr/internal/service"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

// serveStreamableHTTP serves the MCP server over the streamable HTTP
// transport, so remote AI agents can reach it at http://<host>:<port>/mcp.
// The tools are the ones from newMCPServer, identical to the stdio
// transport's; the difference is that every request must authenticate with
// an API key, like the public REST API.
func serveStreamableHTTP(db *gorm.DB, server *mcp.Server, settingsService *service.SettingsService, port int) error {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		// The same server serves every session; the SDK documents this as
		// the way to share one server across sessions.
		return server
	}, nil)

	mux := http.NewServeMux()
	mux.Handle("/mcp", requireAPIKey(settingsService, handler))
	mux.HandleFunc("/healthz", healthHandler(db))

	log.Printf("SubTrackr MCP server (streamable HTTP) listening on http://localhost:%d/mcp", port)
	return http.ListenAndServe(":"+strconv.Itoa(port), mux)
}

// requireAPIKey wraps next so only requests carrying a valid API key reach
// it. The key is read from the same headers as the public REST API —
// Authorization: Bearer <key> (recommended) or X-API-Key: <key> — and checked
// against the same stored keys, so a client needs no separate credentials.
func requireAPIKey(settingsService *service.SettingsService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" {
			if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
				key = strings.TrimPrefix(auth, "Bearer ")
			}
		}
		if key == "" {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "API key required"})
			return
		}
		if _, err := settingsService.ValidateAPIKey(key); err != nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Invalid API key"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// healthHandler reports whether the server can reach its database. Like the
// web server's /healthz it is public, so containers and load balancers can
// probe it without an API key.
func healthHandler(db *gorm.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sqlDB, err := db.DB()
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy", "error": "database connection unavailable"})
			return
		}
		if err := sqlDB.Ping(); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unhealthy", "error": "database ping failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "healthy"})
	}
}

// writeJSON writes a JSON object with the given status, the response shape
// the REST API uses for errors.
func writeJSON(w http.ResponseWriter, status int, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("Warning: could not write HTTP response: %v", err)
	}
}
