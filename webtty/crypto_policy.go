// See LICENSE file in the project root for license information.

package webtty

import (
	"errors"
	"slices"
)

// CryptoSuiteID identifies a complete, immutable WebTTY suite. The values
// occupy their own namespace, independent of the envelope and payload IDs.
type CryptoSuiteID uint32

const (
	CryptoSuiteX25519P256      CryptoSuiteID = 1
	CryptoSuiteP256P256        CryptoSuiteID = 2
	CryptoSuiteXWingP256       CryptoSuiteID = 3
	CryptoSuiteXWingComposite  CryptoSuiteID = 4
	CryptoSuiteX25519Composite CryptoSuiteID = 5
	CryptoSuiteP256Composite   CryptoSuiteID = 6
	CryptoSuiteXWingP384       CryptoSuiteID = 7
	CryptoSuiteX25519P384      CryptoSuiteID = 8
	CryptoSuiteP256P384        CryptoSuiteID = 9
)

// CryptoSuite describes one entry in the WebTTY suite catalogue.
type CryptoSuite struct {
	ID                   CryptoSuiteID
	KeyEnvelope          KeyEnvelopeSuite
	Signature            SignatureSuite
	Payload              PayloadCipherSuite
	HybridKeyExchange    bool
	HybridAuthentication bool
}

// CryptoSuites returns a copy in server preference order. A catalogue entry
// does not imply that a key is provisioned or a build supports the suite.
func CryptoSuites() []CryptoSuite {
	return []CryptoSuite{
		{
			ID:                CryptoSuiteXWingComposite,
			KeyEnvelope:       KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM,
			Signature:         SignatureSuiteMLDSA65ECDSAP384SHA512,
			Payload:           PayloadCipherSuiteAES256GCM,
			HybridKeyExchange: true, HybridAuthentication: true,
		},
		{
			ID:                   CryptoSuiteX25519Composite,
			KeyEnvelope:          KeyEnvelopeSuiteHPKEX25519HKDFSHA256AES256GCM,
			Signature:            SignatureSuiteMLDSA65ECDSAP384SHA512,
			Payload:              PayloadCipherSuiteAES256GCM,
			HybridAuthentication: true,
		},
		{
			ID:                   CryptoSuiteP256Composite,
			KeyEnvelope:          KeyEnvelopeSuiteP256HKDFSHA256AES256GCMRandomNonce,
			Signature:            SignatureSuiteMLDSA65ECDSAP384SHA512,
			Payload:              PayloadCipherSuiteAES256GCMRandomNonce,
			HybridAuthentication: true,
		},
		{
			ID:                CryptoSuiteXWingP384,
			KeyEnvelope:       KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM,
			Signature:         SignatureSuiteECDSAP384SHA384,
			Payload:           PayloadCipherSuiteAES256GCM,
			HybridKeyExchange: true,
		},
		{
			ID:          CryptoSuiteX25519P384,
			KeyEnvelope: KeyEnvelopeSuiteHPKEX25519HKDFSHA256AES256GCM,
			Signature:   SignatureSuiteECDSAP384SHA384,
			Payload:     PayloadCipherSuiteAES256GCM,
		},
		{
			ID:          CryptoSuiteP256P384,
			KeyEnvelope: KeyEnvelopeSuiteP256HKDFSHA256AES256GCMRandomNonce,
			Signature:   SignatureSuiteECDSAP384SHA384,
			Payload:     PayloadCipherSuiteAES256GCMRandomNonce,
		},
		{
			ID:                CryptoSuiteXWingP256,
			KeyEnvelope:       KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM,
			Signature:         SignatureSuiteECDSAP256SHA256,
			Payload:           PayloadCipherSuiteAES256GCM,
			HybridKeyExchange: true,
		},
		{
			ID:          CryptoSuiteX25519P256,
			KeyEnvelope: KeyEnvelopeSuiteHPKEX25519HKDFSHA256AES256GCM,
			Signature:   SignatureSuiteECDSAP256SHA256,
			Payload:     PayloadCipherSuiteAES256GCM,
		},
		{
			ID:          CryptoSuiteP256P256,
			KeyEnvelope: KeyEnvelopeSuiteP256HKDFSHA256AES256GCMRandomNonce,
			Signature:   SignatureSuiteECDSAP256SHA256,
			Payload:     PayloadCipherSuiteAES256GCMRandomNonce,
		},
	}
}

// PostQuantumPolicy applies independently to key exchange and authentication.
type PostQuantumPolicy string

const (
	PostQuantumPreferred PostQuantumPolicy = "preferred"
	PostQuantumRequired  PostQuantumPolicy = "required"
	PostQuantumDisabled  PostQuantumPolicy = "disabled"
)

// CryptoPolicy restricts new sessions. The zero value prefers hybrid
// mechanisms. A nil Suites imposes no extra restriction. An empty list is
// invalid. Policies from different authorities are intersected.
type CryptoPolicy struct {
	KeyExchange    PostQuantumPolicy `json:"keyExchange,omitempty" yaml:"key_exchange"`
	Authentication PostQuantumPolicy `json:"authentication,omitempty" yaml:"authentication"`
	Suites         []CryptoSuiteID   `json:"suites" yaml:"suites"`
}

// ErrNoCryptoSuite reports a valid but incompatible set of requirements.
var ErrNoCryptoSuite = errors.New("no compatible WebTTY crypto suite")

// ErrInvalidCryptoPolicy reports malformed requirements or offers.
var ErrInvalidCryptoPolicy = errors.New("invalid WebTTY crypto policy or offer")

func (p PostQuantumPolicy) allows(hybrid bool) bool {
	switch p {
	case "", PostQuantumPreferred:
		return true
	case PostQuantumDisabled:
		return !hybrid
	case PostQuantumRequired:
		return hybrid
	default:
		return false
	}
}

func (p CryptoPolicy) allows(s CryptoSuite) bool {
	return p.KeyExchange.allows(s.HybridKeyExchange) && p.Authentication.allows(s.HybridAuthentication) && (p.Suites == nil || slices.Contains(p.Suites, s.ID))
}

func lookupCryptoSuite(id CryptoSuiteID) (CryptoSuite, bool) {
	for _, s := range CryptoSuites() {
		if s.ID == id {
			return s, true
		}
	}
	return CryptoSuite{}, false
}

func validateCryptoIDs(ids []CryptoSuiteID) error {
	if len(ids) == 0 || len(ids) > len(CryptoSuites()) {
		return ErrInvalidCryptoPolicy
	}
	for i, id := range ids {
		if _, ok := lookupCryptoSuite(id); !ok || slices.Contains(ids[:i], id) {
			return ErrInvalidCryptoPolicy
		}
	}
	return nil
}

// Validate rejects configuration errors before a session can start.
func (p CryptoPolicy) Validate() error {
	for _, rule := range []PostQuantumPolicy{p.KeyExchange, p.Authentication} {
		if !rule.allows(true) && !rule.allows(false) {
			return ErrInvalidCryptoPolicy
		}
	}
	if p.Suites != nil {
		return validateCryptoIDs(p.Suites)
	}
	return nil
}

func (s CryptoSuite) rank() int {
	rank := 0
	if s.HybridKeyExchange {
		rank += 4
	}
	if s.HybridAuthentication {
		rank += 2
	} else if s.Signature == SignatureSuiteECDSAP384SHA384 {
		rank++
	}
	return rank
}

// SelectCryptoSuite selects from authenticated offers after applying every
// mandatory restriction. Offers must already account for trusted keys and all
// recipients. Server order resolves ties within the same protection class.
func SelectCryptoSuite(server, client []CryptoSuiteID, policies ...CryptoPolicy) (CryptoSuite, error) {
	if validateCryptoIDs(server) != nil || validateCryptoIDs(client) != nil {
		return CryptoSuite{}, ErrInvalidCryptoPolicy
	}
	for _, p := range policies {
		if err := p.Validate(); err != nil {
			return CryptoSuite{}, err
		}
	}
	var selected CryptoSuite
	for _, id := range server {
		s, _ := lookupCryptoSuite(id)
		if !slices.Contains(client, id) || validateProfileKeyEnvelopeSuite(s.KeyEnvelope) != nil || !supportedSignatureSuite(s.Signature) {
			continue
		}
		if slices.ContainsFunc(policies, func(p CryptoPolicy) bool { return !p.allows(s) }) {
			continue
		}
		if selected.ID == 0 || s.rank() > selected.rank() {
			selected = s
		}
	}
	if selected.ID == 0 {
		return CryptoSuite{}, ErrNoCryptoSuite
	}
	return selected, nil
}
