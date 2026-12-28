// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"
)

const (
	keyringVersion    = 2
	maxKeyringSize    = 4 << 20
	maxKeyGenerations = 128
	maxKeyTimestamp   = 253402300799
)

// IdentityUsage scopes a key history to its enrollment authority.
type IdentityUsage string

const (
	IdentityEndpoint  IdentityUsage = "webtty"
	IdentityDevice    IdentityUsage = "workspace-device"
	IdentityService   IdentityUsage = "workspace-service"
	IdentityWorkspace IdentityUsage = "workspace"
)

// Keyring holds an immutable, authenticated key history. Trust in the
// first public record is established out of band at enrollment.
type Keyring struct {
	doc     keyringDocument
	private bool
}

type keyringDocument struct {
	Version uint32          `json:"version"`
	Usage   IdentityUsage   `json:"usage"`
	ID      keyBytes        `json:"id"`
	History []keyGeneration `json:"history"`
}

type keyGeneration struct {
	Number         uint32          `json:"generation"`
	NotBefore      int64           `json:"not_before"`
	NotAfter       int64           `json:"not_after"`
	Revoked        bool            `json:"revoked"`
	RevokedKey     keyBytes        `json:"revoked_id,omitempty"`
	Encryption     []generationKey `json:"encryption"`
	Signing        []generationKey `json:"signing"`
	SecondaryProof keyBytes        `json:"secondary_proof,omitempty"`
	TertiaryProof  keyBytes        `json:"tertiary_proof,omitempty"`
	Proof          keyBytes        `json:"proof,omitempty"`
	Authorization  keyBytes        `json:"authorization,omitempty"`
}

type generationKey struct {
	Algorithm uint32   `json:"algorithm"`
	ID        keyBytes `json:"id"`
	Public    keyBytes `json:"public"`
	Private   keyBytes `json:"private,omitempty"`
}

type keyBytes []byte

func (b keyBytes) MarshalText() ([]byte, error) {
	return []byte(EncodeE2EKeyMaterial(b)), nil
}

func (b *keyBytes) UnmarshalText(text []byte) error {
	value, err := base64.RawURLEncoding.Strict().DecodeString(string(text))
	if err != nil || len(value) == 0 || EncodeE2EKeyMaterial(value) != string(text) {
		return errors.New("invalid WebTTY keyring encoding")
	}
	*b = value
	return nil
}

// KeyringOptions describes a single generation. NotAfter is exclusive.
type KeyringOptions struct {
	Usage      IdentityUsage
	NotBefore  time.Time
	NotAfter   time.Time
	Encryption []KeyEnvelopeSuite
	// Signing lists the primary suite followed by up to two independent
	// classical signers. Only the primary key authorizes rotations and revocations.
	Signing []SignatureSuite
}

// GenerateKeyring creates fresh endpoint keys for all requested suites.
func GenerateKeyring(options KeyringOptions) (*Keyring, error) {
	return newKeyGeneration(nil, nil, options)
}

// ImportKeyring preserves the public identifiers of a version 1 endpoint.
func ImportKeyring(identity WebTTYEndpointIdentity, usage IdentityUsage, from, until time.Time) (*Keyring, error) {
	if err := validateWebTTYEndpointIdentity(identity); err != nil {
		return nil, err
	}
	return newKeyGeneration(nil, &identity, KeyringOptions{
		Usage: usage, NotBefore: from, NotAfter: until,
		Encryption: []KeyEnvelopeSuite{identity.Encryption.KeyEnvelopeSuite},
	})
}

// Rotate signs the next generation with both the current and new signing
// keys. The returned history retains decryption keys but strips old signers.
func (r *Keyring) Rotate(options KeyringOptions) (*Keyring, error) {
	if !r.private || r.doc.Usage != options.Usage || !r.Active(options.NotBefore) {
		return nil, errors.New("WebTTY keyring cannot authorize rotation")
	}
	return newKeyGeneration(r, nil, options)
}

// Revoke appends a terminal authorization. Use a fresh enrollment for recovery.
func (r *Keyring) Revoke(at time.Time) (*Keyring, error) {
	if !r.private || !r.Active(at) {
		return nil, errors.New("WebTTY keyring cannot authorize revocation")
	}
	return r.appendGeneration(keyGeneration{NotBefore: at.Unix(), Revoked: true})
}

func newKeyGeneration(previous *Keyring, imported *WebTTYEndpointIdentity, options KeyringOptions) (*Keyring, error) {
	if options.Encryption == nil && previous == nil && imported == nil {
		options.Encryption = []KeyEnvelopeSuite{DefaultEndpointSuite().KeyEnvelope}
	}
	if len(options.Encryption) == 0 || len(options.Encryption) > 3 {
		return nil, errors.New("invalid WebTTY keyring encryption suites")
	}
	g := keyGeneration{NotBefore: options.NotBefore.Unix(), NotAfter: options.NotAfter.Unix()}
	for i, suite := range options.Encryption {
		if slices.Contains(options.Encryption[:i], suite) {
			return nil, errors.New("duplicate WebTTY keyring encryption suite")
		}
		var key E2EIdentity
		if imported != nil {
			key = imported.Encryption
		} else {
			fresh, err := GenerateE2EIdentityForSuite(suite)
			if err != nil {
				return nil, err
			}
			key = *fresh
		}
		g.Encryption = append(g.Encryption, generationKey{Algorithm: uint32(suite), ID: cloneBytes(key.KeyID), Public: cloneBytes(key.PublicKey), Private: cloneBytes(key.PrivateKey)})
	}
	signing := options.Signing
	if imported != nil {
		suite, err := SigningSuite(imported.Signing.PublicKey)
		if err != nil {
			return nil, err
		}
		signing = []SignatureSuite{suite}
	} else if signing == nil {
		if previous != nil {
			for _, k := range previous.doc.History[len(previous.doc.History)-1].Signing {
				signing = append(signing, SignatureSuite(k.Algorithm))
			}
		} else {
			signing = []SignatureSuite{SignatureSuiteECDSAP384SHA384}
			if slices.Contains(options.Encryption, KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM) {
				signing = []SignatureSuite{DefaultEndpointSuite().Signature}
			}
		}
	}
	if len(signing) < 1 || len(signing) > 3 || len(signing) > 1 && signing[0] != SignatureSuiteMLDSA65ECDSAP384SHA512 {
		return nil, errSigningSuite
	}
	for _, suite := range signing {
		var signer *WebTTYSigningIdentity
		if imported != nil {
			signer = &imported.Signing
		} else {
			fresh, err := GenerateSigningIdentity(suite)
			if err != nil {
				return nil, err
			}
			signer = fresh
		}
		g.Signing = append(g.Signing, generationKey{Algorithm: uint32(suite), ID: cloneBytes(signer.KeyID), Public: cloneBytes(signer.PublicKey), Private: cloneBytes(signer.PrivateKey)})
	}
	if previous == nil {
		previous = &Keyring{doc: keyringDocument{Version: keyringVersion, Usage: options.Usage, ID: cloneBytes(g.Signing[0].ID)}, private: true}
	}
	return previous.appendGeneration(g)
}

func (r *Keyring) appendGeneration(g keyGeneration) (*Keyring, error) {
	if len(r.doc.History) >= maxKeyGenerations {
		return nil, errors.New("WebTTY keyring history limit reached")
	}
	g.Number = uint32(len(r.doc.History) + 1)
	digest := r.doc.digest(g, r.head())
	if !g.Revoked {
		proof, err := signGeneration(g, "possession", digest)
		if err != nil {
			return nil, err
		}
		g.Proof = proof
		if len(g.Signing) >= 2 {
			_, proof, err = signIdentityDigest(rand.Reader, g.Signing[1].signingIdentity(), generationHash(g.Signing[1], "secondary-possession", digest))
			if err != nil {
				return nil, err
			}
			g.SecondaryProof = proof
		}
		if len(g.Signing) == 3 {
			_, proof, err = signIdentityDigest(rand.Reader, g.Signing[2].signingIdentity(), generationHash(g.Signing[2], "tertiary-possession", digest))
			if err != nil {
				return nil, err
			}
			g.TertiaryProof = proof
		}
	}
	next := r.doc
	next.History = slices.Clone(r.doc.History)
	if g.Number > 1 {
		last := &next.History[len(next.History)-1]
		auth, err := signGeneration(*last, "transition", digest)
		if err != nil {
			return nil, err
		}
		g.Authorization = auth
		last.Signing = publicKeys(last.Signing)
	}
	if len(g.RevokedKey) > 0 {
		for i, entry := range next.History {
			for j, k := range entry.Encryption {
				if bytes.Equal(k.ID, g.RevokedKey) {
					keys := slices.Clone(entry.Encryption)
					keys[j].Private = nil
					next.History[i].Encryption = keys
				}
			}
		}
	}
	next.History = append(next.History, g)
	return validateKeyring(next, true)
}

func publicKeys(keys []generationKey) []generationKey {
	out := slices.Clone(keys)
	for i := range out {
		out[i].Private = nil
	}
	return out
}

func (doc keyringDocument) digest(g keyGeneration, previous []byte) []byte {
	out := appendLengthPrefixedString(nil, "rstream-identity-generation-v2")
	out = appendLengthPrefixedString(out, string(doc.Usage))
	out = appendLengthPrefixed(out, doc.ID)
	out = appendLengthPrefixed(out, previous)
	out = appendUint32(out, g.Number)
	out = binary.BigEndian.AppendUint64(out, uint64(g.NotBefore))
	out = binary.BigEndian.AppendUint64(out, uint64(g.NotAfter))
	if g.Revoked {
		out = append(out, 1)
	} else {
		out = append(out, 0)
	}
	for _, keys := range [][]generationKey{g.Encryption, g.Signing} {
		out = appendUint32(out, uint32(len(keys)))
		for _, k := range keys {
			out = appendUint32(out, k.Algorithm)
			out = appendLengthPrefixed(out, k.ID)
			out = appendLengthPrefixed(out, k.Public)
		}
	}
	if len(g.RevokedKey) > 0 {
		out = appendLengthPrefixed(out, g.RevokedKey)
	}
	hash := sha256.Sum256(out)
	return hash[:]
}

func generationHash(key generationKey, purpose string, digest []byte) []byte {
	out := appendLengthPrefixedString(nil, "rstream-identity-"+purpose+"-v2")
	return signatureHash(SignatureSuite(key.Algorithm), appendLengthPrefixed(out, digest))
}

func signGeneration(g keyGeneration, purpose string, digest []byte) ([]byte, error) {
	_, signature, err := signIdentityDigest(rand.Reader, g.Signing[0].signingIdentity(), generationHash(g.Signing[0], purpose, digest))
	return signature, err
}

func verifyGeneration(g keyGeneration, purpose string, digest, signature []byte) error {
	return verifyIdentityDigest(g.Signing[0].Public, generationHash(g.Signing[0], purpose, digest), signature)
}

func (r *Keyring) head() []byte {
	var digest []byte
	for _, g := range r.doc.History {
		digest = r.doc.digest(g, digest)
	}
	return digest
}

// String keeps private material out of formatted diagnostics.
func (r Keyring) String() string {
	return fmt.Sprintf("WebTTY keyring %s generation %d", r.ID(), r.Generation())
}

// GoString redacts secret fields in Go syntax output.
func (r Keyring) GoString() string { return r.String() }

// ID is stable across approved transitions.
func (r *Keyring) ID() string { return EncodeE2EKeyMaterial(r.doc.ID) }

// Fingerprint commits to the complete public key history and its purpose.
func (r *Keyring) Fingerprint() string { return EncodeE2EKeyMaterial(r.head()) }

// Generation is the monotonically increasing, signed revision.
func (r *Keyring) Generation() uint32 { return uint32(len(r.doc.History)) }

// Usage identifies the enrollment authority for this keyring.
func (r *Keyring) Usage() IdentityUsage { return r.doc.Usage }

// Active reports eligibility for new sessions. Never fall back to older keys.
func (r *Keyring) Active(at time.Time) bool {
	if r == nil || len(r.doc.History) == 0 {
		return false
	}
	g := r.doc.History[len(r.doc.History)-1]
	return !g.Revoked && at.Unix() >= g.NotBefore && at.Unix() < g.NotAfter
}

// AcceptUpdate requires a previously trusted prefix. Store the returned
// public state atomically alongside the authorization before acknowledging.
func (r *Keyring) AcceptUpdate(public []byte, at time.Time) (*Keyring, error) {
	next, err := ParsePublicKeyring(public)
	if err != nil {
		return nil, err
	}
	last := next.doc.History[len(next.doc.History)-1]
	if !next.extends(r) || last.NotBefore > at.Unix() || (!last.Revoked && !next.Active(at)) {
		return nil, errors.New("untrusted or inactive WebTTY keyring transition")
	}
	for i := len(r.doc.History); i < len(next.doc.History); i++ {
		g := next.doc.History[i]
		if !g.Revoked && g.Signing[0].Algorithm != next.doc.History[i-1].Signing[0].Algorithm {
			return nil, errors.New("WebTTY signing authority change requires enrollment")
		}
	}
	return next, nil
}

func (r *Keyring) extends(previous *Keyring) bool {
	if len(previous.doc.History) == 0 || len(r.doc.History) <= len(previous.doc.History) || previous.doc.Usage != r.doc.Usage || !bytes.Equal(previous.doc.ID, r.doc.ID) {
		return false
	}
	var digest []byte
	for _, g := range r.doc.History[:len(previous.doc.History)] {
		digest = r.doc.digest(g, digest)
	}
	return bytes.Equal(previous.head(), digest)
}

// PublicJSON exports only the authenticated public record.
func (r *Keyring) PublicJSON() ([]byte, error) {
	doc := r.doc
	doc.History = slices.Clone(doc.History)
	for i := range doc.History {
		g := &doc.History[i]
		g.Encryption = publicKeys(g.Encryption)
		g.Signing = publicKeys(g.Signing)
	}
	return json.Marshal(doc)
}

// PrivateJSON contains decryption secrets for all retained generations.
func (r *Keyring) PrivateJSON() ([]byte, error) {
	if !r.private {
		return nil, errors.New("WebTTY keyring contains no private keys")
	}
	return json.Marshal(r.doc)
}

// ParsePublicKeyring verifies all signatures but does not confer trust on
// an unknown identity. Pin the ID and fingerprint at initial enrollment.
func ParsePublicKeyring(data []byte) (*Keyring, error) {
	return parseKeyring(data, false)
}

// ParsePrivateKeyring verifies each public/private pair and transition.
func ParsePrivateKeyring(data []byte) (*Keyring, error) {
	return parseKeyring(data, true)
}

func parseKeyring(data []byte, private bool) (*Keyring, error) {
	if len(data) == 0 || len(data) > maxKeyringSize {
		return nil, errors.New("invalid WebTTY keyring size")
	}
	var doc keyringDocument
	if err := json.Unmarshal(data, &doc, json.RejectUnknownMembers(true)); err != nil {
		return nil, errors.New("invalid WebTTY keyring encoding")
	}
	return validateKeyring(doc, private)
}

// A standalone P-384 key and a composite key have different identifiers
// even when their ECDSA points coincide. Keep the roles disjoint across the
// whole authenticated history, including keys that are no longer active.
type signingRoles map[string]SignatureSuite

func (roles signingRoles) check(keys []generationKey) error {
	const pointSize = 97 // uncompressed P-384 point at the end of both public encodings
	for _, key := range keys {
		suite := SignatureSuite(key.Algorithm)
		if suite != SignatureSuiteMLDSA65ECDSAP384SHA512 && suite != SignatureSuiteECDSAP384SHA384 {
			continue
		}
		if len(key.Public) < pointSize {
			return errSigningSuite
		}
		point := string(key.Public[len(key.Public)-pointSize:])
		if previous, ok := roles[point]; ok && previous != suite {
			return errors.New("WebTTY signing keys must be independent")
		}
		roles[point] = suite
	}
	return nil
}

func validateKeyring(doc keyringDocument, private bool) (*Keyring, error) {
	switch doc.Usage {
	case IdentityEndpoint, IdentityDevice, IdentityService, IdentityWorkspace:
	default:
		return nil, errors.New("invalid WebTTY keyring usage")
	}
	if doc.Version != keyringVersion || len(doc.ID) != WebTTYSigningKeyIDSize || len(doc.History) == 0 || len(doc.History) > maxKeyGenerations {
		return nil, errors.New("invalid WebTTY keyring metadata")
	}
	seen := make(map[string]bool)
	roles := make(signingRoles)
	revoked := make(map[string]bool)
	for _, g := range doc.History {
		if len(g.RevokedKey) == 0 {
			continue
		}
		if g.Revoked || revoked[string(g.RevokedKey)] {
			return nil, errKeyChange
		}
		revoked[string(g.RevokedKey)] = true
	}
	var previous keyGeneration
	var digest []byte
	for i, g := range doc.History {
		if g.Number != uint32(i+1) || g.NotBefore <= 0 || g.NotBefore > maxKeyTimestamp || g.NotAfter > maxKeyTimestamp {
			return nil, errors.New("invalid WebTTY key generation")
		}
		digest = doc.digest(g, digest)
		if i == 0 {
			if len(g.Authorization) != 0 || g.Revoked || len(g.Signing) == 0 || !bytes.Equal(g.Signing[0].ID, doc.ID) {
				return nil, errors.New("invalid WebTTY keyring anchor")
			}
		} else {
			prev := doc.History[i-1]
			if prev.Revoked || g.NotBefore < prev.NotBefore || g.NotBefore >= prev.NotAfter || verifyGeneration(prev, "transition", digest, g.Authorization) != nil {
				return nil, errors.New("invalid WebTTY keyring transition")
			}
		}
		if g.Revoked {
			if i != len(doc.History)-1 || g.NotAfter != 0 || len(g.Proof)+len(g.SecondaryProof)+len(g.TertiaryProof)+len(g.Encryption)+len(g.Signing) != 0 {
				return nil, errors.New("invalid WebTTY keyring revocation")
			}
			continue
		}
		if len(g.RevokedKey) > 0 && (!seen[string(g.RevokedKey)] || (len(g.RevokedKey) != E2EPayloadKeyIDSize && (len(previous.Signing) < 2 || !slices.ContainsFunc(previous.Signing[1:], func(k generationKey) bool { return bytes.Equal(k.ID, g.RevokedKey) })))) {
			return nil, errKeyChange
		}
		if err := validateGeneration(g, previous, seen, revoked, private, private && i == len(doc.History)-1); err != nil {
			return nil, fmt.Errorf("WebTTY keyring generation %d: %w", i+1, err)
		}
		if err := roles.check(g.Signing); err != nil {
			return nil, err
		}
		previous = g
		if len(g.Signing) == 3 && verifyIdentityDigest(g.Signing[2].Public, generationHash(g.Signing[2], "tertiary-possession", digest), g.TertiaryProof) != nil {
			return nil, errors.New("invalid tertiary signing key proof")
		}
		if len(g.Signing) >= 2 && verifyIdentityDigest(g.Signing[1].Public, generationHash(g.Signing[1], "secondary-possession", digest), g.SecondaryProof) != nil {
			return nil, errors.New("invalid secondary signing key proof")
		}
		if err := verifyGeneration(g, "possession", digest, g.Proof); err != nil {
			return nil, errors.New("invalid WebTTY key possession proof")
		}
	}
	return &Keyring{doc: doc, private: private}, nil
}

func validateGeneration(g, previous keyGeneration, seen, revoked map[string]bool, private, activeSigner bool) error {
	if g.NotAfter <= g.NotBefore || len(g.Encryption) == 0 || len(g.Encryption) > 3 || len(g.Signing) < 1 || len(g.Signing) > 3 || (len(g.Signing) >= 2) != (len(g.SecondaryProof) > 0) || (len(g.Signing) == 3) != (len(g.TertiaryProof) > 0) {
		return errors.New("invalid validity or key count")
	}
	for index, keys := range [][]generationKey{g.Encryption, g.Signing} {
		prior := previous.Encryption
		if index == 1 {
			prior = previous.Signing
		}
		for i, k := range keys {
			if bytes.Equal(g.RevokedKey, k.ID) || (seen[string(k.ID)] && (!keyContinues(prior, k) || g.NotAfter > previous.NotAfter)) || slices.ContainsFunc(keys[:i], func(prev generationKey) bool { return prev.Algorithm == k.Algorithm }) {
				return errors.New("duplicate key ID or algorithm")
			}
			seen[string(k.ID)] = true
		}
	}
	for _, k := range g.Encryption {
		suite := KeyEnvelopeSuite(k.Algorithm)
		kem, size, _, err := e2eKEMParameters(suite)
		if err != nil || len(k.Public) != size || !bytes.Equal(k.ID, E2EKeyID(k.Public)) || (private && !revoked[string(k.ID)]) != (len(k.Private) > 0) {
			return errors.New("invalid encryption key")
		}
		if _, err := kem.NewPublicKey(k.Public); err != nil {
			return errors.New("invalid encryption public key")
		}
		if len(k.Private) > 0 && validateE2EIdentity(k.encryptionIdentity()) != nil {
			return errors.New("invalid encryption key pair")
		}
	}
	for i, k := range g.Signing {
		suite, err := SigningSuite(k.Public)
		if err != nil || k.Algorithm != uint32(suite) || !bytes.Equal(k.ID, WebTTYSigningKeyID(k.Public)) || activeSigner != (len(k.Private) > 0) {
			return errors.New("invalid signing key")
		}
		if i > 0 && (SignatureSuite(g.Signing[0].Algorithm) != SignatureSuiteMLDSA65ECDSAP384SHA512 || (suite != SignatureSuiteECDSAP256SHA256 && suite != SignatureSuiteECDSAP384SHA384)) {
			return errors.New("invalid secondary signing suite")
		}
		if activeSigner && validateWebTTYSigningIdentity(k.signingIdentity()) != nil {
			return errors.New("invalid signing key pair")
		}
	}
	return nil
}

func (k generationKey) signingIdentity() WebTTYSigningIdentity {
	return WebTTYSigningIdentity{KeyID: cloneBytes(k.ID), PublicKey: cloneBytes(k.Public), PrivateKey: cloneBytes(k.Private)}
}

func (k generationKey) encryptionIdentity() E2EIdentity {
	return E2EIdentity{KeyEnvelopeSuite: KeyEnvelopeSuite(k.Algorithm), KeyID: cloneBytes(k.ID), PublicKey: cloneBytes(k.Public), PrivateKey: cloneBytes(k.Private)}
}

// Suites lists the complete combinations in the current valid generation.
func (r *Keyring) Suites(at time.Time) []CryptoSuiteID {
	if !r.Active(at) {
		return nil
	}
	g := r.doc.History[len(r.doc.History)-1]
	var ids []CryptoSuiteID
	for _, suite := range CryptoSuites() {
		if slices.ContainsFunc(g.Encryption, func(key generationKey) bool { return key.Algorithm == uint32(suite.KeyEnvelope) }) && slices.ContainsFunc(g.Signing, func(key generationKey) bool { return key.Algorithm == uint32(suite.Signature) }) {
			ids = append(ids, suite.ID)
		}
	}
	return ids
}

// Select returns the active endpoint for an exact, permitted suite.
func (r *Keyring) Select(id CryptoSuiteID, at time.Time) (*WebTTYEndpointIdentity, error) {
	if !r.Active(at) || !r.private {
		return nil, ErrNoCryptoSuite
	}
	s, err := SelectCryptoSuite(r.Suites(at), []CryptoSuiteID{id})
	if err != nil {
		return nil, err
	}
	g := r.doc.History[len(r.doc.History)-1]
	for _, enc := range g.Encryption {
		if enc.Algorithm != uint32(s.KeyEnvelope) {
			continue
		}
		for _, sign := range g.Signing {
			if sign.Algorithm == uint32(s.Signature) {
				return &WebTTYEndpointIdentity{Encryption: enc.encryptionIdentity(), Signing: sign.signingIdentity()}, nil
			}
		}
	}
	return nil, ErrNoCryptoSuite
}

// PublicEndpoint resolves an active tuple after the caller has pinned the
// record. It does not expose the associated private keys.
func (r *Keyring) PublicEndpoint(suite KeyEnvelopeSuite, at time.Time) (*WebTTYEndpointIdentityPublic, error) {
	if !r.Active(at) {
		return nil, errors.New("no active WebTTY endpoint identity")
	}
	g := r.doc.History[len(r.doc.History)-1]
	for _, k := range g.Encryption {
		if k.Algorithm == uint32(suite) {
			return &WebTTYEndpointIdentityPublic{
				KeyEnvelopeSuite: suite,
				EncryptionKeyID:  cloneBytes(k.ID), EncryptionPublicKey: cloneBytes(k.Public),
				SigningKeyID: cloneBytes(g.Signing[0].ID), SigningPublicKey: cloneBytes(g.Signing[0].Public),
			}, nil
		}
	}
	return nil, errors.New("missing WebTTY endpoint encryption suite")
}

// Endpoint returns a copy of the active key pair for a new session.
func (r *Keyring) Endpoint(suite KeyEnvelopeSuite, at time.Time) (*WebTTYEndpointIdentity, error) {
	if !r.private || !r.Active(at) {
		return nil, errors.New("no active WebTTY endpoint identity")
	}
	g := r.doc.History[len(r.doc.History)-1]
	for _, k := range g.Encryption {
		if k.Algorithm == uint32(suite) {
			return &WebTTYEndpointIdentity{Encryption: k.encryptionIdentity(), Signing: g.Signing[0].signingIdentity()}, nil
		}
	}
	return nil, errors.New("missing WebTTY endpoint encryption suite")
}

// ArchiveRecipient looks up an exact recipient after the caller authorizes
// archive access. Never use historical keys for new sessions or attachment.
func (r *Keyring) ArchiveRecipient(suite KeyEnvelopeSuite, id []byte) (*E2EIdentity, error) {
	if r.private {
		for _, g := range r.doc.History {
			for _, k := range g.Encryption {
				if len(k.Private) > 0 && k.Algorithm == uint32(suite) && bytes.Equal(k.ID, id) {
					key := k.encryptionIdentity()
					return &key, nil
				}
			}
		}
	}
	return nil, errors.New("WebTTY archive recipient unavailable")
}
