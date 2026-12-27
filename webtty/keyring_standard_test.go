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

func TestSelectiveKeyringChanges(t *testing.T) {
	now := time.Unix(1910000000, 0)
	r, err := GenerateKeyring(KeyringOptions{Usage: IdentityEndpoint, NotBefore: now, NotAfter: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/endpoint.json"
	if err := SaveKeyring(path, r, ""); err != nil {
		t.Fatal(err)
	}
	trusted := r
	publicPath := path + ".pub"
	if err := os.WriteFile(publicPath, keyringPublic(t, r), 0600); err != nil {
		t.Fatal(err)
	}
	advance := func(next *Keyring, err error) *Keyring {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		updated, err := UpdatePublicKeyring(publicPath, trusted.Fingerprint(), keyringPublic(t, next), now)
		if err != nil || updated.ID() != r.ID() {
			t.Fatalf("update failed: %v", err)
		}
		if err := SaveKeyring(path, next, trusted.Fingerprint()); err != nil {
			t.Fatal(err)
		}
		restored, err := LoadKeyring(path)
		if err != nil || restored.Fingerprint() != updated.Fingerprint() {
			t.Fatalf("reload: %v", err)
		}
		if _, err := restored.AcceptUpdate(keyringPublic(t, trusted), now); err == nil {
			t.Fatal("rollback accepted")
		}
		if _, err := UpdatePublicKeyring(publicPath, updated.Fingerprint(), keyringPublic(t, trusted), now); err == nil {
			t.Fatal("public file rollback accepted")
		}
		trusted = updated
		return restored
	}
	dual := advance(r.AddSessionSigner(now))
	if _, err := dual.AddSessionSigner(now); err == nil {
		t.Fatal("duplicate signer accepted")
	}
	legacy := advance(dual.AddRecipient(KeyEnvelopeSuiteHPKEX25519HKDFSHA256AES256GCM, now))
	endpoint, err := legacy.Select(CryptoSuiteXWingP256, now)
	if err != nil {
		t.Fatal(err)
	}
	secondary := EncodeE2EKeyMaterial(endpoint.Signing.KeyID)
	recipient := EncodeE2EKeyMaterial(endpoint.Encryption.KeyID)
	replaced := advance(legacy.RotateKey(recipient, now))
	if _, err := replaced.ArchiveRecipient(endpoint.Encryption.KeyEnvelopeSuite, endpoint.Encryption.KeyID); err != nil {
		t.Fatal(err)
	}
	active, err := replaced.Select(CryptoSuiteXWingP256, now)
	if err != nil || !bytes.Equal(active.Signing.KeyID, endpoint.Signing.KeyID) || bytes.Equal(active.Encryption.KeyID, endpoint.Encryption.KeyID) {
		t.Fatalf("incorrect rotation: %v", err)
	}
	purged := advance(replaced.RevokeKey(recipient, now))
	if _, err := purged.ArchiveRecipient(endpoint.Encryption.KeyEnvelopeSuite, endpoint.Encryption.KeyID); err == nil {
		t.Fatal("revoked recipient restored")
	}
	if _, err := purged.RevokeKey(recipient, now); err == nil {
		t.Fatal("repeat revocation accepted")
	}
	if _, err := replaced.ArchiveRecipient(endpoint.Encryption.KeyEnvelopeSuite, endpoint.Encryption.KeyID); err != nil {
		t.Fatal("original keyring mutated")
	}
	only := advance(purged.RevokeKey(secondary, now))
	if _, err := only.Select(CryptoSuiteXWingP256, now); err == nil {
		t.Fatal("revoked session key offered")
	}
	if _, err := only.RevokeKey(only.ID(), now); err == nil {
		t.Fatal("removed primary signer")
	}
	last := advance(only.RotateKey(only.ID(), now))
	if _, err := last.Select(CryptoSuiteXWingComposite, now); err != nil {
		t.Fatal(err)
	}
	if _, err := last.RotateKey(secondary, now); err == nil {
		t.Fatal("removed signer reactivated")
	}
	if _, err := last.AddSessionSigner(now.Add(time.Hour)); err == nil {
		t.Fatal("expired authority accepted")
	}
	tampered := bytes.Replace(keyringPublic(t, last), []byte(recipient), []byte(secondary), 1)
	if _, err := ParsePublicKeyring(tampered); err == nil {
		t.Fatal("tampered public history accepted")
	}
}

func TestKeyringAuthorityChangeRequiresEnrollment(t *testing.T) {
	now := time.Unix(1910000000, 0)
	options := keyringOptions(IdentityEndpoint, now)
	options.Signing = []SignatureSuite{SignatureSuiteECDSAP256SHA256}
	old, err := GenerateKeyring(options)
	if err != nil {
		t.Fatal(err)
	}
	options.Signing = []SignatureSuite{SignatureSuiteMLDSA65ECDSAP384SHA512}
	next, err := old.Rotate(options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.AcceptUpdate(keyringPublic(t, next), now); err == nil {
		t.Fatal("changed authority accepted without enrollment")
	}
	if _, err := ParsePublicKeyring(keyringPublic(t, next)); err != nil {
		t.Fatal(err)
	}
}

func TestThreeWebTTYSigners(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	ring, err := negotiationRing(t).AddSessionSignerForSuite(SignatureSuiteECDSAP384SHA384, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ring.AddSessionSignerForSuite(SignatureSuiteECDSAP384SHA384, now); err == nil {
		t.Fatal("added duplicate curve")
	}
	current := ring.doc.History[len(ring.doc.History)-1]
	if len(current.Signing) != 3 || len(current.TertiaryProof) == 0 {
		t.Fatal("missing separate signing proof")
	}
	data := keyringPublic(t, ring)
	if _, err := ParsePublicKeyring(bytes.Replace(data, []byte("tertiary_proof"), []byte("unexpected"), 1)); err == nil {
		t.Fatal("accepted invalid third proof field")
	}
	for _, removed := range []CryptoSuiteID{CryptoSuiteXWingP384, CryptoSuiteXWingP256} {
		key, err := ring.PublicFor(removed, now)
		if err != nil {
			t.Fatal(err)
		}
		id := EncodeE2EKeyMaterial(key.SigningKeyID)
		rotated, err := ring.RotateKey(id, now)
		if err != nil {
			t.Fatal(err)
		}
		replacement, err := rotated.PublicFor(removed, now)
		if err != nil || bytes.Equal(replacement.SigningKeyID, key.SigningKeyID) {
			t.Fatalf("rotation failed: %v", err)
		}
		next, err := ring.RevokeKey(id, now)
		if err != nil || next.ID() != ring.ID() {
			t.Fatalf("revocation changed identity: %v", err)
		}
		pub, err := ParsePublicKeyring(keyringPublic(t, next))
		if err != nil {
			t.Fatal(err)
		}
		for _, suite := range []CryptoSuiteID{CryptoSuiteXWingComposite, CryptoSuiteXWingP384, CryptoSuiteXWingP256} {
			_, err := pub.PublicFor(suite, now)
			if (err != nil) != (suite == removed) {
				t.Fatalf("revoked %d, suite %d: %v", removed, suite, err)
			}
		}
	}
}

func TestWebTTYSigningRolesRemainSeparateAcrossGenerations(t *testing.T) {
	standalone, err := GenerateSigningIdentity(SignatureSuiteECDSAP384SHA384)
	if err != nil {
		t.Fatal(err)
	}
	hybrid, err := GenerateSigningIdentity(SignatureSuiteMLDSA65ECDSAP384SHA512)
	if err != nil {
		t.Fatal(err)
	}
	primary := generationKey{Algorithm: uint32(SignatureSuiteMLDSA65ECDSAP384SHA512), Public: hybrid.PublicKey}
	independent := generationKey{Algorithm: uint32(SignatureSuiteECDSAP384SHA384), Public: standalone.PublicKey}
	roles := make(signingRoles)
	for range 2 {
		if err := roles.check([]generationKey{primary, independent}); err != nil {
			t.Fatal(err)
		}
	}
	reused := independent
	reused.Public = bytes.Clone(independent.Public)
	copy(reused.Public[len(reused.Public)-97:], primary.Public[len(primary.Public)-97:])
	if roles.check([]generationKey{reused}) == nil {
		t.Fatal("accepted composite component as standalone signer")
	}
	if make(signingRoles).check([]generationKey{reused, primary}) == nil {
		t.Fatal("accepted standalone signer as composite component")
	}
}
