// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go"
	"github.com/spf13/cobra"
)

func TestMCPPublishTunnelProperties(t *testing.T) {
	cmd := mcpPublishTestCommand()
	if err := cmd.Flags().Set("name", "codex-mcp"); err != nil {
		t.Fatalf("failed to set name: %v", err)
	}
	if err := cmd.Flags().Set("label", "application-protocol=custom"); err != nil {
		t.Fatalf("failed to set label: %v", err)
	}
	props, err := newMCPPublishTunnelProperties(cmd)
	if err != nil {
		t.Fatalf("newMCPPublishTunnelProperties returned error: %v", err)
	}
	if props.Name == nil || *props.Name != "codex-mcp" {
		t.Fatalf("unexpected tunnel name: %#v", props.Name)
	}
	if props.Publish == nil || !*props.Publish {
		t.Fatalf("expected published MCP tunnel")
	}
	if props.Protocol == nil || *props.Protocol != rstream.ProtocolHTTP {
		t.Fatalf("expected HTTP protocol: %#v", props.Protocol)
	}
	if props.TokenAuth == nil || !*props.TokenAuth {
		t.Fatalf("expected token auth on published MCP tunnel")
	}
	if props.Labels[mcpApplicationProtocolKey] != mcpApplicationProtocol || props.Labels[mcpTransportLabel] != mcpTransportStreamable || props.Labels[mcpPathLabel] != mcpHTTPPath {
		t.Fatalf("unexpected labels: %#v", props.Labels)
	}
}

func TestMCPPublishPrivateTunnelProperties(t *testing.T) {
	cmd := mcpPublishTestCommand()
	if err := cmd.Flags().Set("no-publish", "true"); err != nil {
		t.Fatalf("failed to set no-publish: %v", err)
	}
	props, err := newMCPPublishTunnelProperties(cmd)
	if err != nil {
		t.Fatalf("newMCPPublishTunnelProperties returned error: %v", err)
	}
	if props.Publish == nil || *props.Publish {
		t.Fatalf("expected private MCP tunnel")
	}
	if props.Protocol != nil || props.HTTPVersion != nil || props.TokenAuth != nil {
		t.Fatalf("private MCP tunnel should not force HTTP edge settings: %#v", props)
	}
}

func TestMCPHTTPHandlerToolsList(t *testing.T) {
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	req := httptest.NewRequest(http.MethodPost, mcpHTTPPath, strings.NewReader(body))
	rec := httptest.NewRecorder()
	newMCPHTTPHandler(nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("MCP-Protocol-Version") != mcpProtocolVersion {
		t.Fatalf("missing MCP protocol header")
	}
	if !strings.Contains(rec.Body.String(), "rstream_webtty_exec") {
		t.Fatalf("tools/list response missing WebTTY exec tool: %s", rec.Body.String())
	}
}

func TestMCPHTTPHandlerRejectsInvalidJSON(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, mcpHTTPPath, strings.NewReader("{"))
	rec := httptest.NewRecorder()
	newMCPHTTPHandler(nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"code":-32700`) {
		t.Fatalf("expected JSON-RPC parse error: %s", rec.Body.String())
	}
}

func TestMCPHTTPConcurrentCallsKeepTheirResponses(t *testing.T) {
	clearRstreamTestEnv(t)
	t.Setenv("RSTREAM_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
	t.Setenv("RSTREAM_AUTHENTICATION_TOKEN", "test-token")
	started := make(chan struct{})
	release, unblock := context.WithCancel(t.Context())
	defer unblock()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/api/projects/tunnels/project/domains/")
		if id == "first" {
			close(started)
			select {
			case <-release.Done():
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"id": id})
	}))
	defer upstream.Close()
	t.Setenv("RSTREAM_API_URL", upstream.URL)
	handler := newMCPHTTPHandler(nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	call := func(id string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"method":"tools/call","params":{"name":"rstream_project_domain_get","arguments":{"project_id":"project","domain_id":%q}}}`, id, id)
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, mcpHTTPPath, strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	check := func(rec *httptest.ResponseRecorder, id string) {
		t.Helper()
		var reply struct {
			ID     string `json:"id"`
			Result struct {
				StructuredContent struct{ ID string } `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || reply.ID != id || reply.Result.StructuredContent.ID != id {
			t.Fatalf("call %s: HTTP %d, response %s", id, rec.Code, rec.Body.String())
		}
	}
	var first *httptest.ResponseRecorder
	done := make(chan struct{})
	go func() {
		defer close(done)
		first = call("first")
	}()
	defer func() {
		unblock()
		<-done
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("first tool call did not reach the control plane")
	}
	check(call("second"), "second")
	if ctx.Err() != nil {
		t.Fatal("second tool call waited for the blocked request")
	}
	unblock()
	<-done
	check(first, "first")
}

func TestMCPHTTPProtocolVersionAndPing(t *testing.T) {
	for _, tt := range []struct {
		name     string
		versions []string
		status   int
	}{
		{"negotiated", []string{mcpProtocolVersion}, http.StatusOK},
		{"legacy without header", nil, http.StatusOK},
		{"unsupported", []string{"2026-07-28"}, http.StatusBadRequest},
		{"ambiguous", []string{mcpProtocolVersion, "2026-07-28"}, http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, mcpHTTPPath, strings.NewReader(`{"jsonrpc":"2.0","id":"probe","method":"ping"}`))
			for _, version := range tt.versions {
				req.Header.Add("MCP-Protocol-Version", version)
			}
			rec := httptest.NewRecorder()
			newMCPHTTPHandler(nil).ServeHTTP(rec, req)
			var reply struct {
				ID     string          `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *mcpError       `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tt.status || reply.ID != "probe" {
				t.Fatalf("status %d, response %s", rec.Code, rec.Body.String())
			}
			if tt.status == http.StatusOK && (string(reply.Result) != "{}" || reply.Error != nil) {
				t.Fatalf("unexpected ping response: %s", rec.Body.String())
			}
			if tt.status == http.StatusBadRequest && (reply.Error == nil || reply.Error.Code != -32600) {
				t.Fatalf("expected a protocol-version rejection: %s", rec.Body.String())
			}
		})
	}
}

func TestServeMCPHTTPCancellationJoinsShutdownWatcher(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen returned error: %v", err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		w.WriteHeader(http.StatusNoContent)
	})}
	ctx, cancel := context.WithCancel(t.Context())
	serveResult := make(chan error, 1)
	go func() { serveResult <- serveMCPHTTP(ctx, server, listener, slog.Default()) }()
	requestResult := make(chan error, 1)
	go func() {
		response, err := http.Get("http://" + listener.Addr().String())
		if err == nil {
			err = response.Body.Close()
		}
		requestResult <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("HTTP handler did not start")
	}
	cancel()
	select {
	case err := <-serveResult:
		t.Fatalf("serveMCPHTTP returned before its shutdown watcher: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-serveResult:
		if err != nil {
			t.Fatalf("serveMCPHTTP returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("serveMCPHTTP did not return after handler shutdown")
	}
	if err := <-requestResult; err != nil {
		t.Fatalf("HTTP request returned error: %v", err)
	}
}

func TestMCPPublishStatusOutput(t *testing.T) {
	cmd := mcpPublishTestCommand()
	output := bytes.Buffer{}
	cmd.SetOut(&output)
	status := mcpPublishStatus{Forwarding: "https://mcp.example", Path: mcpHTTPPath, Published: true, TokenAuth: true, URL: "https://mcp.example/mcp"}
	if err := printMCPPublishStatus(cmd, status); err != nil {
		t.Fatalf("printMCPPublishStatus returned error: %v", err)
	}
	if !strings.Contains(output.String(), "https://mcp.example/mcp") || !strings.Contains(output.String(), "Authorization: Bearer") {
		t.Fatalf("unexpected text output: %q", output.String())
	}
	output.Reset()
	status.Published = false
	if err := printMCPPublishStatus(cmd, status); err != nil {
		t.Fatalf("printMCPPublishStatus returned error: %v", err)
	}
	if strings.Contains(output.String(), "published") || !strings.Contains(output.String(), "available") {
		t.Fatalf("unexpected private text output: %q", output.String())
	}
	status.Published = true
	output.Reset()
	if err := cmd.Flags().Set("output", "json"); err != nil {
		t.Fatalf("failed to set output: %v", err)
	}
	cmd.SetOut(&output)
	if err := printMCPPublishStatus(cmd, status); err != nil {
		t.Fatalf("printMCPPublishStatus returned error: %v", err)
	}
	var decoded mcpPublishStatus
	if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, output.String())
	}
	if decoded.URL != status.URL {
		t.Fatalf("json output url = %q", decoded.URL)
	}
	if !decoded.TokenAuth {
		t.Fatalf("json output token_auth = false")
	}
}

func TestMCPPublishEndpointURLRemovesPrivateDisplaySuffix(t *testing.T) {
	if got := mcpPublishEndpointURL("rstrm://codex-mcp (unpublished)"); got != "rstrm://codex-mcp/mcp" {
		t.Fatalf("private endpoint URL = %q", got)
	}
	if got := mcpPublishEndpointURL("https://codex.example/"); got != "https://codex.example/mcp" {
		t.Fatalf("published endpoint URL = %q", got)
	}
}

func mcpPublishTestCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "publish"}
	cmd.Flags().String("name", "rstream-mcp", "")
	cmd.Flags().Bool("publish", true, "")
	cmd.Flags().Bool("no-publish", false, "")
	cmd.Flags().String("host", "", "")
	cmd.Flags().StringArray("label", nil, "")
	cmd.Flags().String("output", "text", "")
	return cmd
}
