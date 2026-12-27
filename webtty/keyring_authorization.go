// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"time"
)

type clientAuthorization struct {
	Keyring        keyringDocument   `json:"keyring"`
	Authentication PostQuantumPolicy `json:"authentication,omitempty"`
	Session        *sessionApproval  `json:"session,omitempty"`
}

// LoadAuthorizedClientKeyrings loads either a single pinned public history
// or a bounded list of individually approved client histories. Admission
// checks the signing key's validity again on every proof.
func LoadAuthorizedClientKeyrings(path string, server *Keyring, policy CryptoPolicy, authority string) (AuthorizedClientSigningKeyResolver, error) {
	data, err := readKeyringFile(path, false)
	if err != nil {
		return nil, err
	}
	return parseClientAuthorizations(data, time.Now, server, policy, authority)
}

func parseClientAuthorizations(data []byte, clock func() time.Time, server *Keyring, policy CryptoPolicy, authority string) (AuthorizedClientSigningKeyResolver, error) {
	invalid := errors.New("invalid WebTTY client keyring authorization")
	if len(data) > maxKeyringSize {
		return nil, invalid
	}
	var entries []clientAuthorization
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("[")) {
		if authority == "" {
			var approvals []struct {
				Keyring        keyringDocument   `json:"keyring"`
				Authentication PostQuantumPolicy `json:"authentication"`
			}
			if err := json.Unmarshal(data, &approvals, json.RejectUnknownMembers(true)); err != nil || len(approvals) == 0 || len(approvals) > 64 {
				return nil, invalid
			}
			for _, approval := range approvals {
				entries = append(entries, clientAuthorization{Keyring: approval.Keyring, Authentication: approval.Authentication})
			}
		} else {
			var approvals []struct {
				Keyring keyringDocument  `json:"keyring"`
				Session *sessionApproval `json:"session"`
			}
			if err := json.Unmarshal(data, &approvals, json.RejectUnknownMembers(true)); err != nil || len(approvals) == 0 || len(approvals) > 64 {
				return nil, invalid
			}
			for _, approval := range approvals {
				entries = append(entries, clientAuthorization{Keyring: approval.Keyring, Session: approval.Session})
			}
		}
	} else {
		var doc keyringDocument
		if err := json.Unmarshal(data, &doc, json.RejectUnknownMembers(true)); err != nil {
			return nil, invalid
		}
		entries = []clientAuthorization{{Keyring: doc, Authentication: PostQuantumPreferred}}
	}
	type approvedSigner struct {
		public      []byte
		from, until int64
	}
	keys := make(map[string]approvedSigner)
	identities := make(map[string]bool)
	signers := make(map[string]bool)
	now := clock()
	for _, entry := range entries {
		ring, err := validateKeyring(entry.Keyring, false)
		if err != nil || ring.Usage() != IdentityEndpoint || !ring.Active(now) || identities[ring.ID()] {
			return nil, invalid
		}
		identities[ring.ID()] = true
		g := entry.Keyring.History[len(entry.Keyring.History)-1]
		if a := entry.Session; a != nil {
			if authority != EncodeE2EKeyMaterial(WebTTYSigningKeyID(a.Authority)) || entry.Authentication != "" || policy.KeyExchange != PostQuantumRequired || !policy.Authentication.allows(false) || a.verify(server, ring, now) != nil {
				return nil, errSessionApproval
			}
			g.NotBefore = max(g.NotBefore, a.From)
			g.NotAfter = min(g.NotAfter, a.Until)
			entry.Authentication = PostQuantumDisabled
		} else if entry.Authentication == "" || authority != "" {
			return nil, invalid
		}
		count := len(keys)
		for _, k := range g.Signing {
			id := string(k.ID)
			if signers[id] {
				return nil, invalid
			}
			signers[id] = true
			if entry.Authentication.allows(SignatureSuite(k.Algorithm) == SignatureSuiteMLDSA65ECDSAP384SHA512) {
				keys[id] = approvedSigner{k.Public, g.NotBefore, g.NotAfter}
			}
		}
		if len(keys) == count {
			return nil, invalid
		}
	}
	return func(ctx context.Context, id []byte) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		k, ok := keys[string(id)]
		at := clock().Unix()
		if !ok || at < k.from || at >= k.until {
			return nil, nil
		}
		return cloneBytes(k.public), nil
	}, nil
}
