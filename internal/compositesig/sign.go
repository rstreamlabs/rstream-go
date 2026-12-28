//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package compositesig

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha512"
	"crypto/x509"
	"encoding/asn1"
)

const PrivateKeySize = 96

type ecPrivateKey struct {
	Version int
	Scalar  []byte
	Curve   asn1.ObjectIdentifier `asn1:"explicit,tag:0"`
}

func marshalPrivate(pq *mldsa.PrivateKey, ec *ecdsa.PrivateKey) ([]byte, error) {
	scalar, err := ec.Bytes()
	if err != nil {
		return nil, err
	}
	defer clear(scalar)
	der, err := asn1.Marshal(ecPrivateKey{1, scalar, asn1.ObjectIdentifier{1, 3, 132, 0, 34}})
	if err != nil {
		return nil, err
	}
	defer clear(der)
	return append(pq.Bytes(), der...), nil
}

// Generate creates two fresh, independent signing keys and returns their
// combined RFC 10073 private encoding.
func Generate() ([]byte, error) {
	pq, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return nil, err
	}
	ec, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return marshalPrivate(pq, ec)
}

func parsePrivate(private []byte) (*mldsa.PrivateKey, *ecdsa.PrivateKey, error) {
	if len(private) != PrivateKeySize {
		return nil, nil, errInvalid
	}
	pq, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), private[:mldsa.PrivateKeySize])
	if err != nil {
		return nil, nil, errInvalid
	}
	ec, err := x509.ParseECPrivateKey(private[mldsa.PrivateKeySize:])
	if err != nil || ec.Curve != elliptic.P384() {
		return nil, nil, errInvalid
	}
	canonical, err := marshalPrivate(pq, ec)
	defer clear(canonical)
	if err != nil || !bytes.Equal(canonical, private) {
		return nil, nil, errInvalid
	}
	return pq, ec, nil
}

// Public returns the raw public key corresponding to a composite private key.
func Public(private []byte) ([]byte, error) {
	pq, ec, err := parsePrivate(private)
	if err != nil {
		return nil, err
	}
	point, err := ec.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	return append(pq.PublicKey().Bytes(), point...), nil
}

// Sign returns an RFC 10073 signature using randomized signing.
func Sign(private, message []byte, context string) ([]byte, error) {
	pq, ec, err := parsePrivate(private)
	if err != nil {
		return nil, err
	}
	input, err := representative(message, context)
	if err != nil {
		return nil, err
	}
	first, err := pq.Sign(rand.Reader, input, &mldsa.Options{Context: label})
	if err != nil {
		return nil, err
	}
	digest := sha512.Sum384(input)
	second, err := ecdsa.SignASN1(rand.Reader, ec, digest[:])
	if err != nil {
		return nil, err
	}
	return append(first, second...), nil
}
