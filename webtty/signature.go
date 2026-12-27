// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"io"
)

const compositePublicSize = 2049

var errSigningSuite = errors.New("invalid or unsupported WebTTY signature suite")

func supportedSignatureSuite(s SignatureSuite) bool {
	return s == SignatureSuiteECDSAP256SHA256 || s == SignatureSuiteECDSAP384SHA384 || (s == SignatureSuiteMLDSA65ECDSAP384SHA512 && compositeAvailable)
}

// SigningSuite validates a public key before returning its unambiguous
// encoding. An RFC 10073 key must never be treated as two interchangeable keys.
func SigningSuite(public []byte) (SignatureSuite, error) {
	if len(public) == compositePublicSize {
		if err := validateComposite(public); err != nil {
			return 0, err
		}
		return SignatureSuiteMLDSA65ECDSAP384SHA512, nil
	}
	key, err := ParseWebTTYSigningPublicKey(public)
	if err != nil {
		return 0, err
	}
	return ecdsaSuite(key.Curve), nil
}

func ecdsaSuite(curve elliptic.Curve) SignatureSuite {
	switch curve {
	case elliptic.P256():
		return SignatureSuiteECDSAP256SHA256
	case elliptic.P384():
		return SignatureSuiteECDSAP384SHA384
	default:
		return 0
	}
}

func signatureHash(s SignatureSuite, message []byte) []byte {
	if s == SignatureSuiteECDSAP384SHA384 {
		digest := sha512.Sum384(message)
		return digest[:]
	}
	digest := sha256.Sum256(message)
	return digest[:]
}

func validDigestSize(s SignatureSuite, digest []byte) bool {
	if s == SignatureSuiteECDSAP384SHA384 {
		return len(digest) == sha512.Size384
	}
	return supportedSignatureSuite(s) && len(digest) == sha256.Size
}

// GenerateSigningIdentity creates a fresh signing identity for the selected suite.
func GenerateSigningIdentity(suite SignatureSuite) (*WebTTYSigningIdentity, error) {
	switch suite {
	case SignatureSuiteECDSAP256SHA256, SignatureSuiteECDSAP384SHA384:
		curve := elliptic.P256()
		if suite == SignatureSuiteECDSAP384SHA384 {
			curve = elliptic.P384()
		}
		key, err := ecdsa.GenerateKey(curve, rand.Reader)
		if err != nil {
			return nil, err
		}
		return webTTYSigningIdentityFromPrivateKey(key)
	case SignatureSuiteMLDSA65ECDSAP384SHA512:
		return generateComposite()
	default:
		return nil, errSigningSuite
	}
}

func signingIdentityFromKey(private []byte, suite SignatureSuite) (*WebTTYSigningIdentity, error) {
	switch suite {
	case SignatureSuiteECDSAP256SHA256, SignatureSuiteECDSAP384SHA384:
		key, err := ParseWebTTYSigningPrivateKey(private)
		if err != nil || ecdsaSuite(key.Curve) != suite {
			return nil, errSigningSuite
		}
		return webTTYSigningIdentityFromPrivateKey(key)
	case SignatureSuiteMLDSA65ECDSAP384SHA512:
		return compositeIdentity(private)
	default:
		return nil, errSigningSuite
	}
}

func signIdentityDigest(random io.Reader, identity WebTTYSigningIdentity, digest []byte) ([]byte, []byte, error) {

	suite, err := SigningSuite(identity.PublicKey)
	if err != nil {
		return nil, nil, err
	}
	if !validDigestSize(suite, digest) {
		return nil, nil, errSigningSuite
	}
	if suite == SignatureSuiteMLDSA65ECDSAP384SHA512 {
		if err := validateWebTTYSigningIdentity(identity); err != nil {
			return nil, nil, err
		}
		signature, err := signComposite(identity.PrivateKey, append(cloneBytes(identity.KeyID), digest...))
		return cloneBytes(digest), signature, err
	}
	key, err := ParseWebTTYSigningPrivateKey(identity.PrivateKey)
	if err != nil {
		return nil, nil, err
	}
	return signWebTTYProofTranscript(random, key, digest)
}

func verifyIdentityDigest(public, digest, signature []byte) error {
	if len(public) == compositePublicSize {
		if len(digest) != sha256.Size {
			return errSigningSuite
		}
		return verifyComposite(public, append(WebTTYSigningKeyID(public), digest...), signature)
	}
	return verifyWebTTYProofTranscript(public, digest, signature)
}

func validateCompositePair(identity WebTTYSigningIdentity) error {
	parsed, err := compositeIdentity(identity.PrivateKey)
	if err != nil || !bytes.Equal(parsed.PublicKey, identity.PublicKey) || !bytes.Equal(parsed.KeyID, identity.KeyID) {
		return errSigningSuite
	}
	return nil
}
