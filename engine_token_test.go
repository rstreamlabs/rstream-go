// See LICENSE file in the project root for license information.

package rstream

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go/controlplane"
)

func TestEngineGrantSigning(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	app, err := NewApplicationCredentials("app-test", hex.EncodeToString(der))
	if err != nil {
		t.Fatal(err)
	}
	grant := EngineTokenGrant{ProjectID: "project-id", ListTunnels: true, TunnelFields: []string{"id", "name"}}
	token, err := app.SignToken(grant, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatal("invalid JWT")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 132 {
		t.Fatal("invalid ES512 signature")
	}
	sum := sha512.Sum512([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:66]), new(big.Int).SetBytes(sig[66:])) {
		t.Fatal("signature rejected")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Rights    []string        `json:"permissions"`
		Iat       int64           `json:"iat"`
		Exp       int64           `json:"exp"`
		Resources json.RawMessage `json:"resources"`
	}
	if err = json.Unmarshal(payload, &result); err != nil {
		t.Fatal(err)
	}
	if result.Exp-result.Iat != 60 || len(result.Rights) != 1 || result.Rights[0] != "tunnels.resources.read-only" {
		t.Fatalf("incorrect grant: %+v", result)
	}
	if string(result.Resources) != `{"tunnels":{"projects":["project-id"],"scopes":{"clients":{"list":false},"tunnels":{"list":{"select":{"id":true,"name":true}}}}}}` {
		t.Fatalf("unexpected scopes: %s", result.Resources)
	}
	grant.TunnelFields = []string{"unknown"}
	if _, err = app.SignToken(grant, time.Minute); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err = app.SignToken(EngineTokenGrant{ProjectID: "project-id"}, time.Minute); err == nil {
		t.Fatal("empty grant accepted")
	}
	if _, err = app.SignToken(grant, 2*time.Hour); err == nil {
		t.Fatal("invalid lifetime accepted")
	}
}

func TestDelegatedEngineGrant(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/tokens" || r.Header.Get("Authorization") != "Bearer parent" {
			t.Error("wrong endpoint or identity")
		}
		var body controlplane.CreateTokenRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Permissions == nil || !slices.Equal(*body.Permissions, []string{"tunnels.resources.read-only"}) || body.ExpiresIn == nil || *body.ExpiresIn != 60 || body.Resources == nil || string(*body.Resources) != `{"tunnels":{"projects":["p"],"scopes":{"clients":{"list":false},"tunnels":{"list":{"select":{"id":true}}}}}}` {
			t.Error("unexpected grant")
		}
		switch calls.Add(1) {
		case 1:
			_, _ = w.Write([]byte(`{"token":"delegated"}`))
		case 2:
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer server.Close()
	issuer := EngineTokenIssuer{ControlPlane: controlplane.NewClient(server.URL, "parent", controlplane.WithHTTPClient(server.Client()))}
	grant := EngineTokenGrant{ProjectID: "p", ListTunnels: true, TunnelFields: []string{"id"}}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := issuer.CreateToken(canceled, grant, time.Minute); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := issuer.CreateToken(t.Context(), grant, time.Millisecond); err == nil || calls.Load() != 0 {
		t.Fatal("invalid grant reached server")
	}
	if token, err := issuer.CreateToken(t.Context(), grant, time.Minute); err != nil || token != "delegated" {
		t.Fatalf("delegation: %v", err)
	}
	if _, err := issuer.CreateToken(t.Context(), grant, time.Minute); err == nil {
		t.Fatal("empty token accepted")
	}
	var apiErr *controlplane.APIError
	if _, err := issuer.CreateToken(t.Context(), grant, time.Minute); !errors.As(err, &apiErr) || apiErr.StatusCode != 403 || calls.Load() != 3 {
		t.Fatalf("denial: %v", err)
	}
}
