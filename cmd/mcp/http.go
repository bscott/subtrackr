package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"subtrackr/internal/service"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func serveStreamableHTTP(server *mcp.Server, settingsService *service.SettingsService, port int) error {
	log.Printf("SubTrackr MCP server (streamable HTTP) listening on port %d at /mcp", port)
	return newHTTPServer(server, settingsService, port).ListenAndServe()
}

func newHTTPServer(server *mcp.Server, settingsService *service.SettingsService, port int) *http.Server {
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		// The tools never call back to the client, so no session has to be
		// kept. Stored sessions would pile up when clients leave without
		// closing them, and would be lost on a restart.
		Stateless: true,
		// The SDK rejects requests that arrive over loopback with another Host,
		// which is what a reverse proxy on the same machine sends. The check
		// guards servers without authentication against DNS rebinding; here a
		// browser page would still need an API key.
		DisableLocalhostProtection: true,
	})

	mux := http.NewServeMux()
	mux.Handle("/mcp", requireAPIKey(settingsService, handler))

	// Without these a client could hold connections open without ever
	// sending a key.
	return &http.Server{
		Addr:              ":" + strconv.Itoa(port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

// requireAPIKey authenticates requests with an API key from the same store
// as the REST API, but accepts it only as Authorization: Bearer, the header
// MCP clients use for HTTP transports.
func requireAPIKey(settingsService *service.SettingsService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The scheme name is case-insensitive (RFC 9110).
		scheme, key, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") {
			key = ""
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
