package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"subtrackr/internal/database"
	"subtrackr/internal/models"
	"subtrackr/internal/repository"
	"subtrackr/internal/service"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

// TestMCPServerOverStreamableHTTP builds the real subtrackr-mcp binary and
// drives it the way a remote MCP client would: over streamable HTTP,
// authenticating with an API key. It checks that requests without a key and
// with a wrong key are rejected, that a valid key reaches the same tools as the stdio transport, and that a
// create/get/update/stats/delete cycle works over the wire.
func TestMCPServerOverStreamableHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the MCP binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "subtrackr-mcp")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	require.NoError(t, build.Run(), "build cmd/mcp")

	// Seed a database the way the web UI does, including the API key the
	// client will authenticate with.
	dbPath := filepath.Join(dir, "mcp-http.db")
	db, err := database.Initialize(dbPath)
	require.NoError(t, err)
	require.NoError(t, database.RunMigrations(db))
	const apiKey = "sk_subtrackr_mcp_http_test"
	settingsService := service.NewSettingsService(repository.NewSettingsRepository(db))
	_, err = settingsService.CreateAPIKey("MCP HTTP test", apiKey)
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })

	// Start the server on a free port.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())

	var stderr lockedBuffer
	cmd := exec.Command(bin, "--transport", "http", "--port", strconv.Itoa(port))
	cmd.Env = append(os.Environ(), "DATABASE_PATH="+dbPath, "GIN_MODE=release")
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
	waitForHTTPServer(t, fmt.Sprintf("http://127.0.0.1:%d/mcp", port), &stderr)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Rejections: no key and a wrong Bearer key each fail with 401 before
	// the MCP handler runs.
	postInitialize := func() *http.Request {
		req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"test"}}}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		return req
	}
	for _, tc := range []struct {
		name   string
		header func(*http.Request)
		want   string
	}{
		{"no key", func(*http.Request) {}, "API key required"},
		{"wrong bearer key", func(r *http.Request) { r.Header.Set("Authorization", "Bearer not-the-key") }, "Invalid API key"},
	} {
		req := postInitialize()
		tc.header(req)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err, tc.name)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode, "%s: %s", tc.name, body)
		require.Contains(t, string(body), tc.want, tc.name)
		require.Equal(t, "Bearer", resp.Header.Get("WWW-Authenticate"), tc.name)
	}

	// A valid key on the Authorization header reaches the tools.
	client := mcp.NewClient(&mcp.Implementation{Name: "subtrackr-e2e", Version: "test"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   endpoint,
		HTTPClient: &http.Client{Transport: bearerTransport{token: apiKey}},
	}, nil)
	require.NoError(t, err, "connect over streamable HTTP: %s", stderr.String())
	defer session.Close()

	require.Equal(t, "subtrackr", session.InitializeResult().ServerInfo.Name)

	// The tool catalogue is identical to the stdio transport's.
	tools, err := session.ListTools(ctx, nil)
	require.NoError(t, err)
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		require.NotEmpty(t, tool.Description, "tool %s has a description", tool.Name)
	}
	sort.Strings(names)
	require.Equal(t, []string{
		"create_subscription", "delete_subscription", "get_stats",
		"get_subscription", "list_subscriptions", "update_subscription",
	}, names)

	call := func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		require.NoError(t, err, "call %s", name)
		return result
	}
	decode := func(result *mcp.CallToolResult, into any) {
		t.Helper()
		require.False(t, result.IsError, "tool reported an error: %s", textOf(result))
		raw, err := json.Marshal(result.StructuredContent)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, into))
	}
	type subscription struct {
		ID       uint    `json:"id"`
		Name     string  `json:"name"`
		Cost     float64 `json:"cost"`
		Schedule string  `json:"schedule"`
		Status   string  `json:"status"`
	}

	// A create/get/update/stats/delete round trip over the wire.
	var created subscription
	decode(call("create_subscription", map[string]any{"name": "MCP HTTP", "cost": 9.99, "schedule": "Monthly"}), &created)
	require.NotZero(t, created.ID)
	require.Equal(t, "Active", created.Status, "status defaults to Active")

	var fetched subscription
	decode(call("get_subscription", map[string]any{"id": created.ID}), &fetched)
	require.Equal(t, created.ID, fetched.ID)

	var updated subscription
	decode(call("update_subscription", map[string]any{"id": created.ID, "cost": 12.5}), &updated)
	require.Equal(t, 12.5, updated.Cost)
	require.Equal(t, "MCP HTTP", updated.Name, "omitted fields keep their values")
	require.Equal(t, "Monthly", updated.Schedule)

	var stats struct {
		ActiveSubscriptions int     `json:"active_subscriptions"`
		TotalMonthlySpend   float64 `json:"total_monthly_spend"`
	}
	decode(call("get_stats", map[string]any{}), &stats)
	require.Equal(t, 1, stats.ActiveSubscriptions)
	require.InDelta(t, 12.5, stats.TotalMonthlySpend, 0.01)

	var deleted struct {
		Message string `json:"message"`
	}
	decode(call("delete_subscription", map[string]any{"id": created.ID}), &deleted)
	require.Contains(t, deleted.Message, "deleted")
	gone := call("get_subscription", map[string]any{"id": created.ID})
	require.True(t, gone.IsError, "get after delete must fail: %s", textOf(gone))

	// The authenticated calls went through ValidateAPIKey, so the key's
	// usage was counted like the REST API counts it.
	var stored models.APIKey
	require.NoError(t, db.Where("key = ?", apiKey).First(&stored).Error)
	require.Positive(t, stored.UsageCount)
	require.NotNil(t, stored.LastUsed)
}

// TestHTTPServerBehaviour covers what the client round trip above does not:
// requests as a reverse proxy or a hand-written client sends them, that no
// session outlives its request, and that slow connections are cut off.
func TestHTTPServerBehaviour(t *testing.T) {
	db, err := database.Initialize(filepath.Join(t.TempDir(), "mcp-http.db"))
	require.NoError(t, err)
	require.NoError(t, database.RunMigrations(db))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	const apiKey = "sk_subtrackr_mcp_http_test"
	settingsService := service.NewSettingsService(repository.NewSettingsRepository(db))
	_, err = settingsService.CreateAPIKey("MCP HTTP test", apiKey)
	require.NoError(t, err)

	httpServer := newHTTPServer(newMCPServer(nil, settingsService, nil), settingsService, 0)
	require.Positive(t, httpServer.ReadHeaderTimeout)
	require.Positive(t, httpServer.ReadTimeout)
	require.Positive(t, httpServer.IdleTimeout)
	ts := httptest.NewServer(httpServer.Handler)
	t.Cleanup(ts.Close)

	do := func(method, authorization, host, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+"/mcp", strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", authorization)
		if host != "" {
			req.Host = host
		}
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(raw)
	}
	const listTools = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	status, body := do(http.MethodPost, "bearer "+apiKey, "", listTools)
	require.Equal(t, http.StatusOK, status, "lowercase scheme: %s", body)
	require.Contains(t, body, "list_subscriptions", "tools work without a stored session")

	status, body = do(http.MethodPost, "Bearer "+apiKey, "subs.example.com", listTools)
	require.Equal(t, http.StatusOK, status, "proxied Host over loopback: %s", body)

	status, body = do(http.MethodPost, "Basic "+apiKey, "", listTools)
	require.Equal(t, http.StatusUnauthorized, status, "other schemes are refused: %s", body)

	status, _ = do(http.MethodGet, "Bearer "+apiKey, "", "")
	require.Equal(t, http.StatusMethodNotAllowed, status, "no standing stream to keep a session open")
}

// TestUnknownTransportIsRejected pins the flag contract: an unknown
// --transport fails fast, before the database is even opened.
func TestUnknownTransportIsRejected(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the MCP binary")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "subtrackr-mcp")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	require.NoError(t, build.Run(), "build cmd/mcp")

	cmd := exec.Command(bin, "--transport", "carrier-pigeon")
	cmd.Env = append(os.Environ(), "DATABASE_PATH="+filepath.Join(dir, "unused.db"))
	output, err := cmd.CombinedOutput()
	require.Error(t, err, "the binary must refuse to run: %s", output)
	require.Contains(t, string(output), `unknown --transport "carrier-pigeon"`)
	_, statErr := os.Stat(filepath.Join(dir, "unused.db"))
	require.True(t, os.IsNotExist(statErr), "an unknown transport must not touch the database")
}

// bearerTransport sends every request with an Authorization: Bearer header,
// the way an MCP client configured with a token does.
type bearerTransport struct {
	token string
}

func (t bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.Header.Set("Authorization", "Bearer "+t.token)
	return http.DefaultTransport.RoundTrip(clone)
}

// waitForHTTPServer polls url until the server answers, so the test does not
// race the process it just started. Any HTTP response counts as ready: while
// the port is not bound yet the request fails with a connection error, and
// once the server is up the unauthenticated probe gets its 401 from the auth
// middleware.
func waitForHTTPServer(t *testing.T, url string, stderr *lockedBuffer) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("MCP HTTP server did not become ready: %s", stderr.String())
}
