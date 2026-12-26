//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"crypto/rsa"
	"crypto/x509"
	"path/filepath"
	"testing"

	"github.com/rstreamlabs/rstream-go/webtty"
)

func TestWebTTYHybridIdentityProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hybrid.json")
	cmd := newTestWebTTYIdentityCreateCommand(&bytes.Buffer{})
	cmd.Flags().String("crypto-profile", "hybrid", "")
	if err := cmd.Flags().Set("identity-file", path); err != nil {
		t.Fatal(err)
	}
	if err := runWebTTYIdentityCreate(cmd); err != nil {
		t.Fatal(err)
	}
	identity, err := webtty.LoadWebTTYEndpointIdentityFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if identity.Encryption.KeyEnvelopeSuite != webtty.KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM || len(identity.Encryption.PublicKey) != webtty.E2EXWingPublicKeySize {
		t.Fatal("incorrect hybrid identity")
	}
	if err := cmd.Flags().Set("crypto-profile", "default"); err != nil {
		t.Fatal(err)
	}
	if err := runWebTTYIdentityCreate(cmd); err == nil {
		t.Fatal("accepted implicit profile change")
	}
	reloaded, err := webtty.LoadWebTTYEndpointIdentityFile(path)
	if err != nil || !bytes.Equal(identity.Encryption.KeyID, reloaded.Encryption.KeyID) {
		t.Fatal("identity changed")
	}
	suite, err := webTTYKeyEnvelopeSuiteFromAPI("hpke-xwing-hkdf-sha256-aes-256-gcm")
	if err != nil || suite != identity.Encryption.KeyEnvelopeSuite {
		t.Fatal("recorded suite mismatch")
	}
}

func TestWebTTYInternalWebTransportCertificate(t *testing.T) {
	cfg, err := generateWebTTYInternalWebTransportTLSConfig()
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if key, ok := cert.PublicKey.(*rsa.PublicKey); !ok || key.N.BitLen() != 3072 {
		t.Fatal("expected an RSA-3072 internal WebTransport certificate")
	}
}
