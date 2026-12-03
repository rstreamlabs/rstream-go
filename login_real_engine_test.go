//go:build integration

// See LICENSE file in the project root for license information.

package rstream

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"os"
	"testing"
)

func TestRealEngineLogin(t *testing.T) {
	engine := requiredRealEngineEnvironment(t, "RSTREAM_GO_E2E_ENGINE")
	token := requiredRealEngineEnvironment(t, "RSTREAM_GO_E2E_TOKEN")
	client := newRealEngineControlClient(t, engine, token, false)
	defer client.Close()
	if path := os.Getenv("RSTREAM_GO_E2E_TLS_CA_FILE"); path != "" {
		pem, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			t.Fatal("invalid TLS root bundle")
		}
		client.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	}
	got, err := client.Login(t.Context())
	if err != nil || got == nil || *got != engine {
		t.Fatalf("valid Engine Login: %v", err)
	}
	client.Token = StringPtr("invalid-credential")
	var status *APIError
	if _, err := client.Login(t.Context()); !errors.As(err, &status) || status.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid Engine Login: %v", err)
	}
}
