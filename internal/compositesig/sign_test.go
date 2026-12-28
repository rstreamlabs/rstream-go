//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package compositesig

import (
	"bytes"
	"crypto/mldsa"
	"strings"
	"testing"
)

func TestCompositeSignature(t *testing.T) {
	message := []byte("signed proof")
	private, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	public, err := Public(private)
	if err != nil || len(public) != PublicKeySize {
		t.Fatalf("public key: %v", err)
	}
	signature, err := Sign(private, message, "test")
	if err != nil || Verify(public, message, signature, "test") != nil {
		t.Fatalf("signature: %v", err)
	}
	for _, index := range []int{0, mldsa.MLDSA65().SignatureSize(), len(signature) - 1} {
		changed := bytes.Clone(signature)
		changed[index] ^= 1
		if Verify(public, message, changed, "test") == nil {
			t.Fatalf("accepted modified signature at byte %d", index)
		}
	}
	for _, invalid := range [][]byte{nil, signature[:3309], signature[3309:], append(bytes.Clone(signature), 0)} {
		if Verify(public, message, invalid, "test") == nil {
			t.Fatal("accepted incomplete or extended signature")
		}
	}
	if Verify(public, message, signature, "") == nil || Verify(public, nil, signature, "test") == nil || Verify(public[1:], message, signature, "test") == nil {
		t.Fatal("accepted wrong context, message or public key")
	}
	if _, err := Sign(private, message, strings.Repeat("x", 256)); err == nil {
		t.Fatal("oversized context accepted")
	}
	if _, err := Public(private[:len(private)-1]); err == nil {
		t.Fatal("truncated private key accepted")
	}
}
