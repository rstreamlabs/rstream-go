// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"errors"
	"slices"
	"time"
)

var errKeyChange = errors.New("invalid or inactive WebTTY key change")

func (r *Keyring) revision(at time.Time) (keyGeneration, error) {
	if !r.Active(at) || !r.private {
		return keyGeneration{}, errKeyChange
	}
	last := r.doc.History[len(r.doc.History)-1]
	return keyGeneration{NotBefore: at.Unix(), NotAfter: last.NotAfter, Encryption: slices.Clone(last.Encryption), Signing: slices.Clone(last.Signing)}, nil
}

func freshSigner(suite SignatureSuite) (generationKey, error) {
	key, err := GenerateSigningIdentity(suite)
	if err != nil {
		return generationKey{}, err
	}
	return generationKey{Algorithm: uint32(suite), ID: key.KeyID, Public: key.PublicKey, Private: key.PrivateKey}, nil
}

func freshRecipient(suite KeyEnvelopeSuite) (generationKey, error) {
	key, err := GenerateE2EIdentityForSuite(suite)
	if err != nil {
		return generationKey{}, err
	}
	return generationKey{Algorithm: uint32(suite), ID: key.KeyID, Public: key.PublicKey, Private: key.PrivateKey}, nil
}

// AddRecipient provisions an additional envelope algorithm without extending
// the validity of any key already in use.
func (r *Keyring) AddRecipient(suite KeyEnvelopeSuite, at time.Time) (*Keyring, error) {
	g, err := r.revision(at)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(g.Encryption, func(k generationKey) bool { return k.Algorithm == uint32(suite) }) {
		return nil, errKeyChange
	}
	k, err := freshRecipient(suite)
	if err != nil {
		return nil, err
	}
	g.Encryption = append(g.Encryption, k)
	return r.appendGeneration(g)
}

// AddSessionSigner enables independent classical session signatures. Only
// the composite primary may authorize this change.
func (r *Keyring) AddSessionSigner(at time.Time) (*Keyring, error) {
	return r.AddSessionSignerForSuite(SignatureSuiteECDSAP256SHA256, at)
}

// AddSessionSignerForSuite adds a separate classical key under the composite authority.
func (r *Keyring) AddSessionSignerForSuite(suite SignatureSuite, at time.Time) (*Keyring, error) {
	g, err := r.revision(at)
	if err != nil {
		return nil, err
	}
	if r.Usage() != IdentityEndpoint || (suite != SignatureSuiteECDSAP384SHA384 && suite != SignatureSuiteECDSAP256SHA256) || slices.ContainsFunc(g.Signing, func(k generationKey) bool { return k.Algorithm == uint32(suite) }) || SignatureSuite(g.Signing[0].Algorithm) != SignatureSuiteMLDSA65ECDSAP384SHA512 {
		return nil, errKeyChange
	}
	key, err := freshSigner(suite)
	if err != nil {
		return nil, err
	}
	g.Signing = append(g.Signing, key)
	return r.appendGeneration(g)
}

// RotateKey replaces one active key. Previous recipient secrets remain
// available for explicitly authorized replay until individually revoked.
func (r *Keyring) RotateKey(id string, at time.Time) (*Keyring, error) {
	g, err := r.revision(at)
	if err != nil {
		return nil, err
	}
	for i, k := range g.Signing {
		if EncodeE2EKeyMaterial(k.ID) == id {
			g.Signing[i], err = freshSigner(SignatureSuite(k.Algorithm))
			if err != nil {
				return nil, err
			}
			return r.appendGeneration(g)
		}
	}
	for i, k := range g.Encryption {
		if EncodeE2EKeyMaterial(k.ID) == id {
			g.Encryption[i], err = freshRecipient(KeyEnvelopeSuite(k.Algorithm))
			if err != nil {
				return nil, err
			}
			return r.appendGeneration(g)
		}
	}
	return nil, errKeyChange
}

// RevokeKey removes a secondary signer or an active or archived recipient.
// Replace the primary or the last recipient before removing it. The returned
// keyring omits all copies of the revoked recipient secret.
func (r *Keyring) RevokeKey(id string, at time.Time) (*Keyring, error) {
	g, err := r.revision(at)
	if err != nil {
		return nil, err
	}
	for i, k := range g.Signing {
		if i > 0 && EncodeE2EKeyMaterial(k.ID) == id {
			g.RevokedKey = k.ID
			g.Signing = slices.Delete(g.Signing, i, i+1)
			return r.appendGeneration(g)
		}
	}
	for _, entry := range r.doc.History {
		for _, k := range entry.Encryption {
			if len(k.Private) == 0 || EncodeE2EKeyMaterial(k.ID) != id {
				continue
			}
			g.RevokedKey = k.ID
			g.Encryption = slices.DeleteFunc(g.Encryption, func(key generationKey) bool { return bytes.Equal(key.ID, k.ID) })
			if len(g.Encryption) == 0 {
				return nil, errKeyChange
			}
			return r.appendGeneration(g)
		}
	}
	return nil, errKeyChange
}

func keyContinues(keys []generationKey, k generationKey) bool {
	return slices.ContainsFunc(keys, func(prev generationKey) bool {
		return prev.Algorithm == k.Algorithm && bytes.Equal(prev.ID, k.ID) && bytes.Equal(prev.Public, k.Public)
	})
}
