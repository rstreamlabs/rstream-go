//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestKeyringMultipleAlgorithms(t *testing.T) {
	now := time.Unix(1910000000, 0)
	options := keyringOptions(IdentityEndpoint, now)
	options.Encryption = []KeyEnvelopeSuite{KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM, KeyEnvelopeSuiteHPKEX25519HKDFSHA256AES256GCM}
	r, err := GenerateKeyring(options)
	if err != nil {
		t.Fatal(err)
	}
	public, err := ParsePublicKeyring(keyringPublic(t, r))
	if err != nil {
		t.Fatal(err)
	}
	for _, suite := range options.Encryption {
		endpoint, err := r.Endpoint(suite, now)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := public.PublicEndpoint(suite, now)
		if err != nil || !bytes.Equal(expected.EncryptionPublicKey, endpoint.Encryption.PublicKey) || !bytes.Equal(expected.SigningPublicKey, endpoint.Signing.PublicKey) {
			t.Fatalf("public/private mismatch for suite %d: %v", suite, err)
		}
		if _, err := public.Endpoint(suite, now); err == nil {
			t.Fatal("returned signing secrets for a public record")
		}
		if text := fmt.Sprintf("%+v %#v", r, *r); !strings.Contains(text, "generation 1") || len(text) > 200 {
			t.Fatal("unredacted keyring diagnostics")
		}
		endpoint.Encryption.PrivateKey[0] ^= 1
		expected.EncryptionPublicKey[0] ^= 1
	}
	if public.Fingerprint() != r.Fingerprint() {
		t.Fatal("caller mutated keyring")
	}
	options.Encryption[1] = options.Encryption[0]
	if _, err := GenerateKeyring(options); err == nil {
		t.Fatal("duplicate suite accepted")
	}
}

func TestKeyringPublicInterop(t *testing.T) {
	data, err := os.ReadFile("testdata/keyring-public-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParsePublicKeyring(data)
	if err != nil {
		t.Fatal(err)
	}
	if r.Fingerprint() != "Z1B6rHQ9-y3eQJsBHDyE5HWWzuhFjPL-2DW1F13NOVc" || r.Generation() != 2 {
		t.Fatal("public keyring fingerprint mismatch")
	}
}

func TestKeyringJavaScriptRevocation(t *testing.T) {
	data, err := os.ReadFile("testdata/keyring-js-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParsePublicKeyring(data)
	if err != nil {
		t.Fatal(err)
	}
	if r.Fingerprint() != "s7y8Jflzk3RK2IM5ssTuscCHTkG3zhFHnTrOsQVI0GU" || r.Generation() != 3 || r.Usage() != IdentityDevice || r.Active(time.Unix(1910000000, 0)) {
		t.Fatal("JavaScript public keyring revocation mismatch")
	}
}

func TestCompositeJavaScriptKeyring(t *testing.T) {
	data, err := os.ReadFile("testdata/hybrid-js.json")
	if err != nil {
		t.Fatal(err)
	}
	ring, err := ParsePublicKeyring(data)
	if err != nil || ring.Generation() != 2 || ring.Active(time.Unix(1910000060, 0)) {
		t.Fatalf("invalid JavaScript revocation: %v", err)
	}
}
