// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
)

const compositePublicSize = 2049

var errSigningSuite = errors.New("invalid or unsupported WebTTY signature suite")

func supportedSignatureSuite(s SignatureSuite) bool {
	return s == SignatureSuiteECDSAP256SHA256 || (s == SignatureSuiteMLDSA65ECDSAP384SHA512 && compositeAvailable)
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
	if _, err := ParseWebTTYSigningPublicKey(public); err != nil {
		return 0, err
	}
	return SignatureSuiteECDSAP256SHA256, nil
}

// GenerateSigningIdentity creates a fresh signing identity for the selected suite.
func GenerateSigningIdentity(suite SignatureSuite) (*WebTTYSigningIdentity, error) {
	switch suite {
	case SignatureSuiteECDSAP256SHA256:
		key, err := GenerateWebTTYSigningKey()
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
	case SignatureSuiteECDSAP256SHA256:
		return webTTYSigningIdentityFromPrivateKeyDER(private)
	case SignatureSuiteMLDSA65ECDSAP384SHA512:
		return compositeIdentity(private)
	default:
		return nil, errSigningSuite
	}
}

func signIdentityDigest(random io.Reader, identity WebTTYSigningIdentity, digest []byte) ([]byte, []byte, error) {
	if len(digest) != sha256.Size {
		return nil, nil, errSigningSuite
	}
	suite, err := SigningSuite(identity.PublicKey)
	if err != nil {
		return nil, nil, err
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
	if len(digest) != sha256.Size {
		return errSigningSuite
	}
	if len(public) == compositePublicSize {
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
