//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go/webtty/pb"
	"google.golang.org/protobuf/proto"
)

func negotiationRing(t *testing.T) *Keyring {
	t.Helper()
	opts := keyringOptions(IdentityEndpoint, time.Now().UTC().Truncate(time.Second))
	opts.Encryption = []KeyEnvelopeSuite{KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM, KeyEnvelopeSuiteHPKEX25519HKDFSHA256AES256GCM}
	opts.Signing = []SignatureSuite{SignatureSuiteMLDSA65ECDSAP384SHA512, SignatureSuiteECDSAP256SHA256}
	ring, err := GenerateKeyring(opts)
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

func TestWebTTYSessionPolicyChange(t *testing.T) {
	serverKeys, clientKeys := negotiationRing(t), negotiationRing(t)
	now := time.Now()
	for _, keys := range []**Keyring{&serverKeys, &clientKeys} {
		updated, err := (*keys).AddSessionSignerForSuite(SignatureSuiteECDSAP384SHA384, now)
		if err != nil {
			t.Fatal(err)
		}
		*keys = updated
	}
	pin, err := ParsePublicKeyring(keyringPublic(t, serverKeys))
	if err != nil {
		t.Fatal(err)
	}
	authorized := make(map[string][]byte)
	for _, id := range []CryptoSuiteID{1, 4, 7} {
		client, err := clientKeys.PublicFor(id, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		authorized[string(client.SigningKeyID)] = client.SigningPublicKey
	}
	required := true
	handler := NewWebTTYHandler(testServerConfig(ServerConfig{
		RequireSessionKeyGrant:      &required,
		RequireClientProof:          &required,
		EndpointKeyring:             serverKeys,
		AuthorizedClientSigningKeys: authorized,
	}))
	server := httptest.NewServer(handler)
	defer server.Close()
	defer handler.Shutdown(t.Context())
	config := &SessionConfig{
		URL:            testWebTTYURL(server.URL),
		CmdArgs:        testShellCommand("printf ok", "[Console]::Out.Write('ok')"),
		Keyrings:       &ClientKeyrings{Identity: clientKeys, Server: pin, IncludeClient: true, KeyContext: []byte("test/keyring")},
		ClientDeviceID: "device",
	}
	for _, tc := range []struct {
		id     CryptoSuiteID
		policy CryptoPolicy
	}{
		{4, CryptoPolicy{}},
		{7, CryptoPolicy{Authentication: PostQuantumDisabled}},
		{3, CryptoPolicy{Suites: []CryptoSuiteID{3}}},
		{8, CryptoPolicy{KeyExchange: PostQuantumDisabled, Authentication: PostQuantumDisabled}},
		{5, CryptoPolicy{KeyExchange: PostQuantumDisabled}},
		{1, CryptoPolicy{Suites: []CryptoSuiteID{1}}},
		{4, CryptoPolicy{Authentication: PostQuantumRequired, KeyExchange: PostQuantumRequired}},
	} {
		config.CryptoPolicy = tc.policy
		session, err := OpenClientSession(t.Context(), config)
		if err != nil {
			t.Fatalf("suite %d: %v", tc.id, err)
		}
		if suite, ok := session.CryptoSuite(); !ok || suite.ID != tc.id || len(session.runtime.cfg.PayloadCrypto.SessionKeyGrant.KeyEnvelopes) != 2 {
			t.Fatalf("got suite %d, want %d with two recipients", suite.ID, tc.id)
		}
		stdout, stderr, status, err := collectClientSessionOutput(t, session)
		if stdout != "ok" || stderr != "" || status != 0 || err != nil {
			t.Fatalf("session: %q, %q, %d, %v", stdout, stderr, status, err)
		}
	}
	config.CryptoPolicy = CryptoPolicy{Suites: []CryptoSuiteID{2}}
	if _, err := OpenClientSession(t.Context(), config); !errors.Is(err, ErrNoCryptoSuite) {
		t.Fatalf("missing keys: %v", err)
	}
	if handler.Config().EndpointIdentity != nil || config.PayloadCrypto != nil {
		t.Fatal("selected keys escaped into shared configuration")
	}
}

func TestWebTTYNegotiationIntegrity(t *testing.T) {
	rings := &ClientKeyrings{Identity: negotiationRing(t), Server: negotiationRing(t)}
	now := time.Now()
	client := &clientRuntime{cfg: &ClientConfig{Keyrings: rings}}
	hello, err := client.clientHello(WebTTYTransportWebSocket)
	if err != nil {
		t.Fatal(err)
	}
	server := &session{cfg: &ServerConfig{EndpointKeyring: rings.Server}}
	if err := server.negotiate(hello, now); err != nil {
		t.Fatal(err)
	}
	if server.negotiate(hello, now) == nil {
		t.Fatal("accepted a second negotiation")
	}
	reply := &pb.ServerHello{ProtocolVersion: 2, Selection: server.selection}
	reply.AuthRequirement = pb.AuthRequirement_AUTH_REQUIREMENT_CLIENT_PROOF
	hash := negotiationDigest(reply.Selection)
	if err := client.acceptSelection(reply, now); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*pb.ServerHello){
		"nonce":                     func(h *pb.ServerHello) { h.Selection.Client.Challenge[0] ^= 1 },
		"version":                   func(h *pb.ServerHello) { h.ProtocolVersion = 1 },
		"client policy":             func(h *pb.ServerHello) { h.Selection.Client.Authentication = "disabled" },
		"missing invitation":        func(h *pb.ServerHello) { h.Selection = nil },
		"unknown suite":             func(h *pb.ServerHello) { h.Selection.Server.Suites[0] = 255 },
		"lower suite":               func(h *pb.ServerHello) { h.Selection.Suite = 1 },
		"duplicate suite":           func(h *pb.ServerHello) { h.Selection.Server.Suites = []uint32{4, 4} },
		"unoffered protocol":        func(h *pb.ServerHello) { h.Selection.Server.Versions = []uint32{1} },
		"missing proof requirement": func(h *pb.ServerHello) { h.AuthRequirement = 0 },
		"server policy":             func(h *pb.ServerHello) { h.Selection.Server.KeyExchange = "required" },
	} {
		modified := proto.CloneOf(reply)
		change(modified)
		if err := client.acceptSelection(modified, now); err == nil {
			t.Errorf("accepted modified %s", name)
		}
	}
	reordered := proto.CloneOf(reply.Selection)
	reordered.Server.Suites[1], reordered.Server.Suites[2] = reordered.Server.Suites[2], reordered.Server.Suites[1]
	if bytes.Equal(hash, negotiationDigest(reordered)) {
		t.Fatal("order of server offers missing from negotiation digest")
	}
	if err := client.acceptSelection(reply, now.Add(500*24*time.Hour)); err == nil {
		t.Fatal("used expired keys")
	}
}

func TestWebTTYClientApprovals(t *testing.T) {
	dual, other := negotiationRing(t), negotiationRing(t)
	now := time.Now()
	clock := func() time.Time { return now }
	one := `{"authentication":"required","keyring":` + string(keyringPublic(t, dual)) + `}`
	two := `{"authentication":"disabled","keyring":` + string(keyringPublic(t, other)) + `}`
	resolve, err := parseClientAuthorizations([]byte("["+one+","+two+"]"), clock, nil, CryptoPolicy{}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ring    *Keyring
		suite   CryptoSuiteID
		allowed bool
	}{{dual, 4, true}, {dual, 3, false}, {other, 3, true}, {other, 4, false}} {
		endpoint, err := tc.ring.PublicFor(tc.suite, now)
		if err != nil {
			t.Fatal(err)
		}
		key, err := resolve(t.Context(), endpoint.SigningKeyID)
		if err != nil || bytes.Equal(key, endpoint.SigningPublicKey) != tc.allowed {
			t.Errorf("suite %d allowed=%v: %v", tc.suite, tc.allowed, err)
		}
	}
	for _, input := range []string{"[]", "[" + one + "," + one + "]", `[{"session":null,` + one[1:] + "]", `[{"keyring":` + string(keyringPublic(t, other)) + `}]`, `[{"authentication":"auto","keyring":` + string(keyringPublic(t, other)) + `}]`} {
		if _, err := parseClientAuthorizations([]byte(input), clock, nil, CryptoPolicy{}, ""); err == nil {
			t.Fatal("invalid approvals accepted")
		}
	}
	endpoint, err := dual.PublicFor(4, now)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if key, err := resolve(t.Context(), endpoint.SigningKeyID); err != nil || key != nil {
		t.Fatal("expired approval still active")
	}
}
