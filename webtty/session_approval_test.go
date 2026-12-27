//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"encoding/json/v2"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go/internal/compositesig"
)

func TestSessionApprovalScope(t *testing.T) {
	server := negotiationRing(t)
	now := time.Now().Truncate(time.Second)
	client, err := GenerateKeyring(KeyringOptions{Usage: IdentityEndpoint, NotBefore: now, NotAfter: now.Add(time.Hour), Signing: []SignatureSuite{SignatureSuiteECDSAP256SHA256}})
	if err != nil {
		t.Fatal(err)
	}
	pin := func(r *Keyring) *Keyring {
		t.Helper()
		pub, err := ParsePublicKeyring(keyringPublic(t, r))
		if err != nil {
			t.Fatal(err)
		}
		return pub
	}
	issuer, err := GenerateSigningIdentity(SignatureSuiteMLDSA65ECDSAP384SHA512)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(input []byte) ([]byte, error) {
		return compositesig.Sign(issuer.PrivateKey, input, "rstream-workspace-v2")
	}
	authority := EncodeE2EKeyMaterial(issuer.KeyID)
	issue := func(d time.Duration) ([]byte, error) {
		return IssueSessionApproval(pin(server), pin(client), issuer.PublicKey, sign, now, d)
	}
	if _, err := issue(16 * time.Minute); err == nil {
		t.Fatal("excessive admission window")
	}
	data, err := issue(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("private")) || bytes.Contains(data, []byte(EncodeE2EKeyMaterial(issuer.PrivateKey))) {
		t.Fatal("private material in session approval")
	}
	policy := CryptoPolicy{KeyExchange: PostQuantumRequired}
	at := now
	clock := func() time.Time { return at }
	resolve, err := parseClientAuthorizations(data, clock, server, policy, authority)
	if err != nil {
		t.Fatal(err)
	}
	public, err := client.PublicFor(3, now)
	if err != nil {
		t.Fatal(err)
	}
	key, err := resolve(t.Context(), public.SigningKeyID)
	if err != nil || !bytes.Equal(key, public.SigningPublicKey) {
		t.Fatal("approved key missing")
	}
	for _, bad := range []struct {
		ring   *Keyring
		policy CryptoPolicy
		pin    string
	}{{nil, policy, authority}, {negotiationRing(t), policy, authority}, {server, CryptoPolicy{}, authority}, {server, CryptoPolicy{KeyExchange: PostQuantumRequired, Authentication: PostQuantumRequired}, authority}, {server, policy, ""}, {server, policy, client.ID()}} {
		if _, err := parseClientAuthorizations(data, clock, bad.ring, bad.policy, bad.pin); err == nil {
			t.Fatal("out-of-scope session approval accepted")
		}
	}
	var entries []clientAuthorization
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	entries[0].Session.Until--
	altered, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseClientAuthorizations(altered, clock, server, policy, authority); err == nil {
		t.Fatal("altered admission window accepted")
	}
	if _, err := parseClientAuthorizations(keyringPublic(t, client), clock, server, policy, authority); err == nil {
		t.Fatal("unsigned admission under a pinned authority")
	}
	at = now.Add(5 * time.Minute)
	if key, err := resolve(t.Context(), public.SigningKeyID); err != nil || key != nil {
		t.Fatal("expired session approval")
	}
}
