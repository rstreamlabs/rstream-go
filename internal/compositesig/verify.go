//go:build !rstream_fips

// See LICENSE file in the project root for license information.

// Package compositesig implements the ML-DSA-65 / ECDSA P-384 profile from
// RFC 10073, sections 3, 4 and 6. Only the complete key and signature are
// accepted. The component keys have no independent application use.
package compositesig

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/sha512"
	"errors"
)

const (
	label         = "COMPSIG-MLDSA65-ECDSA-P384-SHA512"
	prefix        = "CompositeAlgorithmSignatures2025"
	PublicKeySize = 1952 + 97
	maxECDSASize  = 104
)

var errInvalid = errors.New("invalid ML-DSA-65 and ECDSA P-384 composite signature or key")

func representative(message []byte, context string) ([]byte, error) {
	if len(context) > 255 {
		return nil, errInvalid
	}
	digest := sha512.Sum512(message)
	out := append([]byte(prefix+label), byte(len(context)))
	out = append(out, context...)
	return append(out, digest[:]...), nil
}

func parsePublic(public []byte) (*mldsa.PublicKey, *ecdsa.PublicKey, error) {
	if len(public) != PublicKeySize {
		return nil, nil, errInvalid
	}
	params := mldsa.MLDSA65()
	pq, err := mldsa.NewPublicKey(params, public[:params.PublicKeySize()])
	if err != nil {
		return nil, nil, errInvalid
	}
	ec, err := ecdsa.ParseUncompressedPublicKey(elliptic.P384(), public[params.PublicKeySize():])
	if err != nil {
		return nil, nil, errInvalid
	}
	return pq, ec, nil
}

// ValidatePublic checks the RFC 10073 raw public key encoding.
func ValidatePublic(public []byte) error {
	_, _, err := parsePublic(public)
	return err
}

// Verify validates both components with the same application context.
func Verify(public, message, signature []byte, context string) error {
	split := mldsa.MLDSA65().SignatureSize()
	if len(signature) <= split || len(signature) > split+maxECDSASize {
		return errInvalid
	}
	pq, ec, err := parsePublic(public)
	if err != nil {
		return err
	}
	input, err := representative(message, context)
	if err != nil {
		return err
	}
	digest := sha512.Sum384(input)
	if !ecdsa.VerifyASN1(ec, digest[:], signature[split:]) || mldsa.Verify(pq, input, signature[:split], &mldsa.Options{Context: label}) != nil {
		return errInvalid
	}
	return nil
}
