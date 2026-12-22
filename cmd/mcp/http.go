package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"subtrackr/internal/service"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func serveStreamableHTTP(server *mcp.Server, settingsService *service.SettingsService, port int) error {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)

	mux := http.NewServeMux()
	mux.Handle("/mcp", requireAPIKey(settingsService, handler))

	log.Printf("SubTrackr MCP server (streamable HTTP) listening on http://localhost:%d/mcp", port)
	return http.ListenAndServe(":"+strconv.Itoa(port), mux)
}

// requireAPIKey authenticates requests with an API key from the same store
// as the REST API, but accepts it only as Authorization: Bearer, the header
// MCP clients use for HTTP transports.
func requireAPIKey(settingsService *service.SettingsService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := ""
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			key = strings.TrimPrefix(auth, "Bearer ")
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

func writeJSON(w http.ResponseWriter, status int, body map[string]string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("Warning: could not write HTTP response: %v", err)
	}
}
