// See LICENSE file in the project root for license information.

package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go"
)

func TestEngineTokenIssuerFromEnv(t *testing.T) {
	clearRstreamEnv(t)
	for _, key := range []string{"RSTREAM_CLIENT_ID", "RSTREAM_CLIENT_SECRET", "RSTREAM_MTLS_CERT_FILE", "RSTREAM_MTLS_KEY_FILE"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("RSTREAM_CONFIG", writeTestConfig(t, Config{
		Version: 1,
		Environments: []Environment{{
			APIURL: DefaultAPIURL(),
			Auth:   &Auth{Token: &Token{Storage: &TokenStorage{Kind: TokenStorageInline, Value: "login"}}},
		}},
	}))
	if saved, err := NewEngineTokenIssuerFromEnv(); err != nil || saved.ControlPlane == nil {
		t.Fatalf("login without project: %v", err)
	}
	t.Setenv("RSTREAM_ENGINE", "p.example.test:443")
	t.Setenv("RSTREAM_AUTHENTICATION_TOKEN", "device")
	if _, err := NewEngineTokenIssuerFromEnv(); err == nil || !strings.Contains(err.Error(), "RSTREAM_API_URL") {
		t.Fatalf("unbound bearer: %v", err)
	}
	t.Setenv("RSTREAM_API_URL", "http://api.example.test")
	if _, err := NewEngineTokenIssuerFromEnv(); err == nil {
		t.Fatal("expected HTTPS requirement")
	}
	t.Setenv("RSTREAM_API_URL", "https://api.example.test")
	issuer, err := NewEngineTokenIssuerFromEnv()
	if err != nil || issuer.ControlPlane == nil {
		t.Fatalf("managed issuer: %v", err)
	}
	t.Setenv("RSTREAM_CLIENT_ID", "backend")
	if _, err := NewEngineTokenIssuerFromEnv(); err == nil {
		t.Fatal("incomplete key pair selected bearer")
	}
	key, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RSTREAM_CLIENT_SECRET", hex.EncodeToString(der))
	if _, err := NewEngineTokenIssuerFromEnv(); err == nil {
		t.Fatal("accepted ambiguous identity")
	}
	t.Setenv("RSTREAM_AUTHENTICATION_TOKEN", "")
	issuer, err = NewEngineTokenIssuerFromEnv()
	if err != nil || issuer.ControlPlane != nil {
		t.Fatalf("local issuer: %v", err)
	}
	token, err := issuer.CreateToken(t.Context(), rstream.EngineTokenGrant{ProjectID: "project", ListClients: true}, time.Minute)
	if err != nil || strings.Count(token, ".") != 2 {
		t.Fatalf("sign token: %v", err)
	}
}
