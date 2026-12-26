//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/rstreamlabs/rstream-go/webtty/pb"
)

func TestHybridEndpointTransports(t *testing.T) {
	const suite = KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM
	t.Run("websocket", func(t *testing.T) { testWebTTYRoundTripWebSocket(t, suite) })
	t.Run("plain", func(t *testing.T) { testWebTTYRoundTripPlain(t, suite) })
	t.Run("webtransport", func(t *testing.T) { testWebTTYRoundTripWebTransport(t, suite) })
}

func TestHybridEndpointProof(t *testing.T) {
	const suite = KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM
	testAttachProofForSuite(t, suite)
	id, err := GenerateWebTTYEndpointIdentityForSuite(suite)
	if err != nil {
		t.Fatal(err)
	}
	public := id.Public()
	runtime := &clientRuntime{cfg: &ClientConfig{ExpectedServerIdentity: &public}}
	hello := signedServerHelloForTest(t, id, WebTTYTransportWebSocket, "workspace", "project", "server", "session", AuthRequirementClientProof)
	if err := runtime.verifyServerHello(hello, WebTTYTransportWebSocket); err != nil {
		t.Fatal(err)
	}
	classic := pb.KeyEnvelopeSuite_KEY_ENVELOPE_SUITE_HPKE_X25519_HKDF_SHA256_AES_256_GCM
	hello.KeyEnvelopeSuites = append(hello.KeyEnvelopeSuites, classic)
	if runtime.verifyServerHello(hello, WebTTYTransportWebSocket) == nil {
		t.Fatal("accepted additional suite")
	}
	hello.KeyEnvelopeSuites = []pb.KeyEnvelopeSuite{classic}
	if runtime.verifyServerHello(hello, WebTTYTransportWebSocket) == nil {
		t.Fatal("accepted substituted suite")
	}
	grant := &pb.SessionKeyGrant{KeyEnvelopeSuite: classic, PayloadSuite: pb.PayloadCipherSuite_PAYLOAD_CIPHER_SUITE_AES_256_GCM}
	if _, _, err := webTTYProofSuites(grant, suite); err == nil {
		t.Fatal("accepted classical grant")
	}
}

func TestHybridEnvelopeRoundTrip(t *testing.T) {
	const suite = KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM
	id, err := GenerateE2EIdentityForSuite(suite)
	if err != nil {
		t.Fatal(err)
	}
	recipient := E2ERecipient{PublicKey: id.PublicKey}
	client, err := NewE2EClientPayloadCrypto(E2EPayloadCryptoConfig{Recipients: []E2ERecipient{recipient}})
	if err != nil {
		t.Fatal(err)
	}
	grant := client.SessionKeyGrant
	if grant.KeyEnvelopeSuite != suite || len(grant.KeyEnvelopes) != 1 || len(grant.KeyEnvelopes[0].EncapsulatedKey) != E2EXWingEncapsulatedKeySize {
		t.Fatal("unexpected hybrid grant")
	}
	server, err := NewE2EServerPayloadCrypto(grant, *id)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := server.EncryptStdout(t.Context(), []byte("stdout"))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := client.DecryptStdout(t.Context(), encrypted)
	if err != nil || string(plain) != "stdout" {
		t.Fatalf("hybrid stdout: %v", err)
	}
	classic, err := GenerateE2EIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewE2EClientPayloadCrypto(E2EPayloadCryptoConfig{Recipients: []E2ERecipient{recipient, {PublicKey: classic.PublicKey}}}); err == nil {
		t.Fatal("mixed recipient suites accepted")
	}
	for name, change := range map[string]func(*SessionKeyGrant){
		"tampered":  func(g *SessionKeyGrant) { g.KeyEnvelopes[0].EncapsulatedKey[0] ^= 1 },
		"truncated": func(g *SessionKeyGrant) { g.KeyEnvelopes[0].EncapsulatedKey = g.KeyEnvelopes[0].EncapsulatedKey[:32] },
		"context":   func(g *SessionKeyGrant) { g.KeyContext = []byte("other") },
		"suite":     func(g *SessionKeyGrant) { g.KeyEnvelopeSuite = KeyEnvelopeSuiteHPKEX25519HKDFSHA256AES256GCM },
		"unknown":   func(g *SessionKeyGrant) { g.KeyEnvelopeSuite = 99 },
	} {
		t.Run(name, func(t *testing.T) {
			changed := *grant
			changed.KeyEnvelopes = []KeyEnvelope{grant.KeyEnvelopes[0]}
			changed.KeyEnvelopes[0].EncapsulatedKey = bytes.Clone(grant.KeyEnvelopes[0].EncapsulatedKey)
			change(&changed)
			if _, err := NewE2EServerPayloadCrypto(&changed, *id); err == nil {
				t.Fatal("invalid grant accepted")
			}
		})
	}
}

func TestHybridEnvelopeFromJavaScript(t *testing.T) {
	raw, err := os.ReadFile("testdata/xwing-js.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct{ ID, Enc, Wrapped, Nonce, Ciphertext []byte }
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	id, err := E2EIdentityFromPrivateKeyForSuite(make([]byte, E2EXWingPrivateKeySize), KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM)
	if err != nil {
		t.Fatal(err)
	}
	grant := &SessionKeyGrant{
		PayloadSuite: PayloadCipherSuiteAES256GCM,
		PayloadKeyID: v.ID, KeyContext: []byte("webtty/test"),
		KeyEnvelopeSuite: id.KeyEnvelopeSuite,
		KeyEnvelopes:     []KeyEnvelope{{RecipientKeyID: id.KeyID, EncapsulatedKey: v.Enc, WrappedKey: v.Wrapped}},
	}
	c, err := NewE2EServerPayloadCrypto(grant, *id)
	if err != nil {
		t.Fatal(err)
	}
	msg := &EncryptedPayload{
		Ciphertext: v.Ciphertext, PlaintextLength: 5,
		PayloadCrypto: &PayloadCryptoMetadata{
			PayloadSuite: grant.PayloadSuite, PayloadKeyID: v.ID,
			Nonce: v.Nonce, AADContext: grant.KeyContext,
		},
	}
	plain, err := c.DecryptStdin(t.Context(), msg)
	if err != nil || string(plain) != "xwing" {
		t.Fatalf("JavaScript stdin: %v", err)
	}
}
