//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go/webtty/pb"
	"google.golang.org/protobuf/proto"
)

func TestHybridEndpointProofs(t *testing.T) {
	for _, id := range []CryptoSuiteID{CryptoSuiteXWingComposite, CryptoSuiteX25519Composite, CryptoSuiteP256Composite} {
		server, err := GenerateEndpoint(id)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := EncodeWebTTYEndpointIdentityJSON(*server)
		if err != nil {
			t.Fatal(err)
		}
		server, err = DecodeWebTTYEndpointIdentityJSON(encoded)
		if err != nil {
			t.Fatal(err)
		}
		client, err := GenerateEndpoint(id)
		if err != nil {
			t.Fatal(err)
		}
		testMutualAuthSession(t, server, client)
		if id != CryptoSuiteXWingComposite {
			continue
		}
		testAttachProofForIdentity(t, client, client.Encryption.KeyEnvelopeSuite)
		public := server.Public()
		runtime := &clientRuntime{cfg: &ClientConfig{ExpectedServerIdentity: &public}}
		hello := signedServerHelloForTest(t, server, WebTTYTransportWebSocket, "workspace", "project", "server", "session", AuthRequirementClientProof)
		if err := runtime.verifyServerHello(hello, WebTTYTransportWebSocket); err != nil {
			t.Fatal(err)
		}
		for label, change := range map[string]func(*pb.ServerHello){
			"ML-DSA":            func(h *pb.ServerHello) { h.ServerProof.Signature[0] ^= 1 },
			"ECDSA":             func(h *pb.ServerHello) { h.ServerProof.Signature[3312] ^= 1 },
			"missing component": func(h *pb.ServerHello) { h.ServerProof.Signature = h.ServerProof.Signature[:3309] },
			"nonce":             func(h *pb.ServerHello) { h.SessionNonce = h.SessionNonce[:31] },
			"session":           func(h *pb.ServerHello) { h.SessionId += "2" },
			"proof suite":       func(h *pb.ServerHello) { h.ServerProof.SignatureSuite = 1 },
			"key ID":            func(h *pb.ServerHello) { h.ServerProof.SigningKeyId[0] ^= 1 },
			"auth suite":        func(h *pb.ServerHello) { h.SignatureSuites = []pb.SignatureSuite{1} },
		} {
			modified := proto.CloneOf(hello)
			change(modified)
			if runtime.verifyServerHello(modified, WebTTYTransportWebSocket) == nil {
				t.Fatalf("accepted invalid %s", label)
			}
		}
	}
}

func TestCompositeKeyringContinuity(t *testing.T) {
	now := time.Unix(1910000000, 0)
	options := keyringOptions(IdentityEndpoint, now)
	options.Encryption = []KeyEnvelopeSuite{
		KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM,
		KeyEnvelopeSuiteHPKEX25519HKDFSHA256AES256GCM,
		KeyEnvelopeSuiteP256HKDFSHA256AES256GCMRandomNonce,
	}
	options.Signing = []SignatureSuite{SignatureSuiteMLDSA65ECDSAP384SHA512, SignatureSuiteECDSAP256SHA256}
	first, err := GenerateKeyring(options)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []CryptoSuiteID{1, 2, 3, 4, 5, 6} {
		endpoint, err := first.Select(id, now)
		if err != nil {
			t.Fatal(err)
		}
		expected, _ := lookupCryptoSuite(id)
		suite, err := SigningSuite(endpoint.Signing.PublicKey)
		if err != nil || suite != expected.Signature || endpoint.Encryption.KeyEnvelopeSuite != expected.KeyEnvelope {
			t.Fatalf("wrong tuple for %d", id)
		}
	}
	old, err := first.Select(4, now)
	if err != nil {
		t.Fatal(err)
	}
	options.Signing = nil
	next, err := first.Rotate(options)
	if err != nil || !slices.Equal(first.Suites(now), next.Suites(now)) {
		t.Fatalf("rotation: %v", err)
	}
	if _, err := first.AcceptUpdate(keyringPublic(t, next), now); err != nil {
		t.Fatal(err)
	}
	data, err := next.PrivateJSON()
	if err != nil || bytes.Contains(data, []byte(EncodeE2EKeyMaterial(old.Signing.PrivateKey))) {
		t.Fatalf("signer retirement: %v", err)
	}
	if _, err := next.ArchiveRecipient(old.Encryption.KeyEnvelopeSuite, old.Encryption.KeyID); err != nil {
		t.Fatal(err)
	}
	revoked, err := next.Revoke(now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.AcceptUpdate(keyringPublic(t, revoked), now); err != nil || revoked.Active(now) {
		t.Fatalf("revocation: %v", err)
	}
	next.doc.History[1].SecondaryProof = nil
	if _, err := validateKeyring(next.doc, true); err == nil {
		t.Fatal("accepted missing secondary proof")
	}
}
