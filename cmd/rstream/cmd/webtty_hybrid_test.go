//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/webtty"
)

func TestWebTTYHybridIdentityProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hybrid.json")
	var output bytes.Buffer
	cmd := newTestWebTTYIdentityCreateCommand(&output)
	cmd.Flags().String("crypto-profile", "hybrid", "")
	if err := cmd.Flags().Set("identity-file", path); err != nil {
		t.Fatal(err)
	}
	if err := runWebTTYIdentityCreate(cmd); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Encryption key algorithm: "+webtty.WebTTYKeyAlgorithmXWing+"\n") {
		t.Error("missing hybrid encryption algorithm in identity output")
	}
	identity, err := webtty.LoadWebTTYEndpointIdentityFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if identity.Encryption.KeyEnvelopeSuite != webtty.KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM || len(identity.Encryption.PublicKey) != webtty.E2EXWingPublicKeySize {
		t.Fatal("incorrect hybrid identity")
	}
	if err := cmd.Flags().Set("crypto-profile", "classical"); err != nil {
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

func TestWebTTYHybridKnownServerReplay(t *testing.T) {
	t.Setenv("RSTREAM_DATA_DIR", t.TempDir())
	for _, key := range []string{webTTYIdentityFileEnv, webTTYIdentityEnv, webTTYKnownServerKeyEnv, webTTYKnownServersFileEnv} {
		t.Setenv(key, "")
	}
	const suite = webtty.KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM
	server, err := webtty.GenerateWebTTYEndpointIdentityForSuite(suite)
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"classical", "hybrid"} {
		t.Run(profile, func(t *testing.T) {
			name := "operator-" + profile
			create := newTestWebTTYIdentityCreateCommand(&bytes.Buffer{})
			create.Flags().String("crypto-profile", profile, "")
			if err := create.Flags().Set("name", name); err != nil {
				t.Fatal(err)
			}
			if err := runWebTTYIdentityCreate(create); err != nil {
				t.Fatal(err)
			}
			add := newTestWebTTYKnownServerCommand(&bytes.Buffer{}, true)
			if err := add.Flags().Set("key", webtty.KnownServerEndpointIdentityString(server.Public())); err != nil {
				t.Fatal(err)
			}
			if err := add.Flags().Set("client-identity", name); err != nil {
				t.Fatal(err)
			}
			if err := runWebTTYKnownServerAdd(add, "shell-"+profile); err != nil {
				t.Fatal(err)
			}
			cmd := newTestWebTTYClientCommand()
			if err := cmd.Flags().Set("known-server", "shell-"+profile); err != nil {
				t.Fatal(err)
			}
			cfg, err := webTTYClientCryptoWithRuntime(t.Context(), cmd, nil)
			if profile == "classical" {
				if err == nil || !strings.Contains(err.Error(), "--crypto-profile") {
					t.Fatalf("expected guidance for incompatible operator identity, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			grant := cfg.PayloadCrypto.SessionKeyGrant
			if grant.KeyEnvelopeSuite != suite || len(grant.KeyEnvelopes) != 2 {
				t.Fatal("expected one hybrid envelope each for server and operator")
			}
			producer, err := webtty.NewE2EServerPayloadCrypto(grant, server.Encryption)
			if err != nil {
				t.Fatal(err)
			}
			encrypted, err := producer.EncryptStdout(t.Context(), []byte("recorded stdout"))
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := runWebTTYIdentityList(newTestWebTTYIdentityListCommand(&output)); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), "algorithm="+webtty.WebTTYKeyAlgorithmXWing+"\n") {
				t.Fatal("missing hybrid identity in local profile list")
			}
			operator, err := webTTYClientEndpointIdentityByName(name)
			if err != nil {
				t.Fatal(err)
			}
			checkHybridRecording(t, grant, operator.Encryption, encrypted)
		})
	}
}

func checkHybridRecording(t *testing.T, grant *webtty.SessionKeyGrant, operator webtty.E2EIdentity, encrypted *webtty.EncryptedPayload) {
	t.Helper()
	for _, envelope := range grant.KeyEnvelopes {
		if !bytes.Equal(envelope.RecipientKeyID, operator.KeyID) {
			continue
		}
		recorded := *grant
		wrapped := envelope.WrappedKey
		envelope.WrappedKey = nil
		recorded.KeyEnvelopes = []webtty.KeyEnvelope{envelope}
		material := rstream.WebTTYKeyGrantDecryptMaterial{Crypto: testWebTTYKeyGrantMetadata(t, &recorded), WrappedKey: wrapped}
		decoded, err := webTTYSessionKeyGrantEnvelopeFromGrant(material)
		if err != nil {
			t.Fatal(err)
		}
		replay, err := webtty.NewE2EServerPayloadCrypto(decoded, operator)
		if err != nil {
			t.Fatal(err)
		}
		metadata := testWebTTYPayloadCryptoMetadata(t, encrypted.PayloadCrypto)
		event := rstream.WebTTYSessionEvent{
			Type:              rstream.WebTTYSessionEventData,
			StreamType:        rstream.WebTTYStreamTypeStdout,
			Crypto:            &metadata,
			PayloadCiphertext: encrypted.Ciphertext,
			PayloadLength:     int(encrypted.PlaintextLength),
		}
		session := &rstream.WebTTYSession{EncryptionMode: rstream.WebTTYEncryptionModeE2E}
		plaintext, ok, err := webTTYDecryptSessionEventPayload(t.Context(), nil, session, event, replay)
		if err != nil || !ok || string(plaintext) != "recorded stdout" {
			t.Fatalf("operator replay failed: %v", err)
		}
		return
	}
	t.Fatal("missing operator envelope")
}

func TestWebTTYInternalWebTransportCertificate(t *testing.T) {
	cmd := newTestWebTTYServerCommand()
	keyType, err := cmd.Flags().GetString("internal-tls-key-type")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := generateWebTTYInternalWebTransportTLSConfig(keyType)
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

func TestWebTTYInternalWebTransportP384Certificate(t *testing.T) {
	cfg, err := generateWebTTYInternalWebTransportTLSConfig("p384")
	if err != nil {
		t.Fatal(err)
	}
	cert := cfg.Certificates[0].Leaf
	if key, ok := cert.PublicKey.(*ecdsa.PublicKey); !ok || key.Curve != elliptic.P384() || cert.KeyUsage != x509.KeyUsageDigitalSignature || cert.SignatureAlgorithm != x509.ECDSAWithSHA384 {
		t.Fatal("expected a signing-only P-384 certificate")
	}
	for _, value := range []string{"", "rsa1024", "p256"} {
		if _, err := generateWebTTYInternalWebTransportTLSConfig(value); err == nil {
			t.Fatalf("unexpected key type %q", value)
		}
	}
	cmd := newTestWebTTYServerCommand()
	if err := cmd.Flags().Set("internal-tls-key-type", "p384"); err != nil {
		t.Fatal(err)
	}
	if err := validateWebTTYServerFlags(cmd); err == nil || !strings.Contains(err.Error(), "--internal-tls-key-type") {
		t.Fatalf("unexpected key selection outside WebTransport over rstream: %v", err)
	}
}

func TestWebTTYExplicitSignatureChoice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "endpoint.json")
	var output bytes.Buffer
	cmd := newTestWebTTYIdentityCreateCommand(&output)
	cmd.Flags().String("crypto-profile", "hybrid", "")
	cmd.Flags().String("signature", "", "")
	if err := cmd.Flags().Set("identity-file", path); err != nil {
		t.Fatal(err)
	}
	set := func(name, value string) {
		t.Helper()
		if err := cmd.Flags().Set(name, value); err != nil {
			t.Fatal(err)
		}
	}
	set("signature", "mldsa65-ecdsa-p384-sha512")
	set("crypto-profile", "fips-compatible")
	if runWebTTYIdentityCreate(cmd) == nil {
		t.Fatal("accepted a hybrid signer for fips-compatible")
	}
	set("crypto-profile", "hybrid")
	if err := runWebTTYIdentityCreate(cmd); err != nil || !strings.Contains(output.String(), "Signing key algorithm: mldsa65-ecdsa-p384-sha512") {
		t.Fatalf("create hybrid: %v", err)
	}
	for _, value := range []string{"ecdsa-p256-sha256", "unsupported", ""} {
		set("signature", value)
		if runWebTTYIdentityCreate(cmd) == nil {
			t.Fatalf("accepted %q for existing composite identity", value)
		}
	}
	set("signature", "mldsa65-ecdsa-p384-sha512")
	if err := runWebTTYIdentityCreate(cmd); err != nil {
		t.Fatal(err)
	}
}
