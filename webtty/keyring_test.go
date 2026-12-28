// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func keyringOptions(usage IdentityUsage, now time.Time) KeyringOptions {
	return KeyringOptions{Usage: usage, NotBefore: now, NotAfter: now.Add(time.Hour), Encryption: []KeyEnvelopeSuite{defaultE2EKeyEnvelopeSuite()}}
}

func testKeyring(t *testing.T, usage IdentityUsage, now time.Time) *Keyring {
	t.Helper()
	r, err := GenerateKeyring(keyringOptions(usage, now))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func keyringPublic(t *testing.T, r *Keyring) []byte {
	t.Helper()
	public, err := r.PublicJSON()
	if err != nil || bytes.Contains(public, []byte(`"private"`)) {
		t.Fatalf("invalid public export: %v", err)
	}
	return public
}

func TestKeyringRotationAndReplayFIPSCompatible(t *testing.T) {
	now := time.Unix(1910000000, 0)
	identity, err := GenerateWebTTYEndpointIdentityForSuite(defaultE2EKeyEnvelopeSuite())
	if err != nil {
		t.Fatal(err)
	}
	r, err := ImportKeyring(*identity, IdentityEndpoint, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if r.ID() != EncodeE2EKeyMaterial(identity.Signing.KeyID) || !r.Active(now) || r.Active(now.Add(-time.Second)) || r.Active(now.Add(time.Hour)) {
		t.Fatal("import lost identity or validity boundaries")
	}
	old := identity.Encryption
	session, err := NewE2EClientPayloadCrypto(E2EPayloadCryptoConfig{
		KeyEnvelopeSuite: old.KeyEnvelopeSuite,
		Recipients:       []E2ERecipient{{KeyEnvelopeSuite: old.KeyEnvelopeSuite, KeyID: old.KeyID, PublicKey: old.PublicKey}},
	})
	if err != nil {
		t.Fatal(err)
	}
	event, err := session.EncryptStdin(t.Context(), []byte("historical data"))
	if err != nil {
		t.Fatal(err)
	}
	trusted, err := ParsePublicKeyring(keyringPublic(t, r))
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Minute)
	next, err := r.Rotate(keyringOptions(IdentityEndpoint, later))
	if err != nil {
		t.Fatal(err)
	}
	if next.ID() != r.ID() || next.Generation() != 2 || next.Fingerprint() == r.Fingerprint() {
		t.Fatal("inconsistent keyring revisions")
	}
	public := keyringPublic(t, next)
	if _, err := trusted.AcceptUpdate(public, now); err == nil {
		t.Fatal("accepted a future rotation")
	}
	trusted, err = trusted.AcceptUpdate(public, later)
	if err != nil || trusted.Fingerprint() != next.Fingerprint() {
		t.Fatalf("trust update failed: %v", err)
	}
	if _, err := trusted.AcceptUpdate(keyringPublic(t, r), later); err == nil {
		t.Fatal("accepted rollback")
	}
	private, err := next.PrivateJSON()
	if err != nil || bytes.Contains(private, []byte(EncodeE2EKeyMaterial(identity.Signing.PrivateKey))) {
		t.Fatalf("rotation retained a signing secret: %v", err)
	}
	restored, err := ParsePrivateKeyring(private)
	if err != nil {
		t.Fatal(err)
	}
	current, err := restored.Endpoint(old.KeyEnvelopeSuite, later)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewE2EServerPayloadCrypto(session.SessionKeyGrant, current.Encryption); err == nil {
		t.Fatal("new key decrypted an older grant")
	}
	retained, err := restored.ArchiveRecipient(old.KeyEnvelopeSuite, old.KeyID)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := NewE2EServerPayloadCrypto(session.SessionKeyGrant, *retained)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.DecryptStdin(t.Context(), event)
	if err != nil || string(got) != "historical data" {
		t.Fatalf("archive access failed: %v", err)
	}
	if _, err := trusted.ArchiveRecipient(old.KeyEnvelopeSuite, old.KeyID); err == nil {
		t.Fatal("public record supplied a decryption secret")
	}
	revoked, err := restored.Revoke(later)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trusted.AcceptUpdate(keyringPublic(t, revoked), later); err != nil {
		t.Fatal(err)
	}
	if _, err := revoked.Endpoint(old.KeyEnvelopeSuite, later); err == nil {
		t.Fatal("revoked endpoint usable")
	}
	if _, err := revoked.Rotate(keyringOptions(IdentityEndpoint, later)); err == nil {
		t.Fatal("revoked signing authority usable")
	}
}

func TestKeyringValidation(t *testing.T) {
	now := time.Unix(1910000000, 0)
	first := testKeyring(t, IdentityDevice, now)
	second, err := first.Rotate(keyringOptions(IdentityDevice, now))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Rotate(keyringOptions(IdentityEndpoint, now)); err == nil {
		t.Fatal("accepted a change of purpose")
	}
	if _, err := first.Rotate(keyringOptions(IdentityDevice, now.Add(time.Hour))); err == nil {
		t.Fatal("accepted an expired signer")
	}
	raw, err := second.PrivateJSON()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePublicKeyring(raw); err == nil {
		t.Fatal("accepted private keys in public record")
	}
	for name, edit := range map[string]func(*keyringDocument){
		"purpose":       func(d *keyringDocument) { d.Usage = IdentityService },
		"anchor":        func(d *keyringDocument) { d.ID[0] ^= 1 },
		"number":        func(d *keyringDocument) { d.History[1].Number++ },
		"expiry":        func(d *keyringDocument) { d.History[0].NotAfter++ },
		"repeated key":  func(d *keyringDocument) { d.History[1].Encryption = d.History[0].Encryption },
		"private key":   func(d *keyringDocument) { d.History[0].Encryption[0].Private = d.History[1].Encryption[0].Private },
		"old signer":    func(d *keyringDocument) { d.History[0].Signing[0].Private = d.History[1].Signing[0].Private },
		"missing proof": func(d *keyringDocument) { d.History[1].Proof = nil },
		"authorization": func(d *keyringDocument) { d.History[1].Authorization[0] ^= 1 },
		"revocation":    func(d *keyringDocument) { d.History[1].Revoked = true },
	} {
		t.Run(name, func(t *testing.T) {
			var d keyringDocument
			if err := json.Unmarshal(raw, &d); err != nil {
				t.Fatal(err)
			}
			edit(&d)
			data, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParsePrivateKeyring(data); err == nil {
				t.Fatal("invalid record accepted")
			}
		})
	}
	for _, bad := range [][]byte{
		append(bytes.Clone(raw), '0'),
		bytes.Replace(raw, []byte(`"version":2`), []byte(`"version":2,"version":2`), 1),
		bytes.Replace(raw, []byte(`"version":2`), []byte(`"version":2,"unknown":1`), 1),
		keyringPublic(t, second),
	} {
		if _, err := ParsePrivateKeyring(bad); err == nil {
			t.Fatal("invalid JSON or incomplete keyring accepted")
		}
	}
}

func TestKeyringFileCompareAndSwap(t *testing.T) {
	now := time.Unix(1910000000, 0)
	r := testKeyring(t, IdentityService, now)
	path := filepath.Join(t.TempDir(), "keys", "identity.json")
	if err := SaveKeyring(path, r, ""); err != nil {
		t.Fatal(err)
	}
	if err := SaveKeyring(path, r, ""); err == nil {
		t.Fatal("overwrote a keyring on creation")
	}
	a, err := r.Rotate(keyringOptions(IdentityService, now))
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Revoke(now)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, next := range []*Keyring{a, b} {
		wg.Go(func() { results <- SaveKeyring(path, next, r.Fingerprint()) })
	}
	wg.Wait()
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatal("expected exactly one accepted transition")
	}
	got, err := LoadKeyring(path)
	if err != nil || got.Generation() != 2 {
		t.Fatalf("load after concurrent update: %v", err)
	}
	if runtime.GOOS != "windows" {
		link := path + ".link"
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKeyring(link); err == nil {
			t.Fatal("followed a private keyring symlink")
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKeyring(path); err == nil {
			t.Fatal("read an exposed private file")
		}
	}
}
