// See LICENSE file in the project root for license information.

package webtty

import (
	"encoding/json/v2"
	"errors"
	"slices"
	"time"
)

const maxSessionApproval = 15 * time.Minute

var errSessionApproval = errors.New("invalid or expired WebTTY session approval")

// The authority is a locally trusted public workspace key. The signed
// approval binds both complete histories. No capability for workspace key
// management or recovery is passed to the client.
type sessionApproval struct {
	Authority keyBytes `json:"authority"`
	From      int64    `json:"not_before"`
	Until     int64    `json:"not_after"`
	Signature keyBytes `json:"signature"`
}

func (a sessionApproval) payload(server, client *Keyring) ([]byte, error) {
	suites := client.Suites(time.Unix(a.From, 0))
	if len(suites) != 1 {
		return nil, errSessionApproval
	}
	return json.Marshal(struct {
		Client    string        `json:"client"`
		NotAfter  int64         `json:"not_after"`
		NotBefore int64         `json:"not_before"`
		Server    string        `json:"server"`
		Suite     CryptoSuiteID `json:"suite"`
		Type      string        `json:"type"`
		Version   int           `json:"v"`
	}{client.Fingerprint(), a.Until, a.From, server.Fingerprint(), suites[0], "workspace.webtty.session.approve", 1})
}

func (a sessionApproval) allowed(server, client *Keyring, now time.Time) bool {
	if server == nil || client == nil {
		return false
	}
	suites := client.Suites(now)
	return len(suites) == 1 && (suites[0] == CryptoSuiteXWingP384 || suites[0] == CryptoSuiteXWingP256) && server.Usage() == IdentityEndpoint && client.Usage() == IdentityEndpoint &&
		server.ID() != client.ID() && len(a.Authority) == compositePublicSize &&
		a.From > 0 && a.From <= now.Unix() && a.Until > now.Unix() && a.Until-a.From <= int64(maxSessionApproval/time.Second) &&
		slices.Contains(server.Suites(now), suites[0]) && slices.Contains(server.Suites(now), CryptoSuiteXWingComposite) &&

		a.From >= server.doc.History[len(server.doc.History)-1].NotBefore && a.From >= client.doc.History[len(client.doc.History)-1].NotBefore &&
		a.Until <= server.doc.History[len(server.doc.History)-1].NotAfter && a.Until <= client.doc.History[len(client.doc.History)-1].NotAfter
}

func (a sessionApproval) verify(server, client *Keyring, now time.Time) error {
	if !a.allowed(server, client, now) {
		return errSessionApproval
	}
	data, err := a.payload(server, client)
	if err != nil || verifyWorkspaceApproval(a.Authority, data, a.Signature) != nil {
		return errSessionApproval
	}
	return nil
}

// IssueSessionApproval creates a short-lived authorization for one
// independently pinned X-Wing / ECDSA client. The caller must establish
// workspace authority and verify both public fingerprints before signing.
func IssueSessionApproval(server, client *Keyring, authority []byte, sign func([]byte) ([]byte, error), now time.Time, validity time.Duration) ([]byte, error) {
	a := sessionApproval{Authority: authority, From: now.Unix(), Until: now.Add(validity).Unix()}
	if sign == nil || validity <= 0 || validity%time.Second != 0 || !a.allowed(server, client, now) || client.private || server.private {
		return nil, errSessionApproval
	}
	data, err := a.payload(server, client)
	if err != nil {
		return nil, err
	}
	a.Signature, err = sign(data)
	if err != nil {
		return nil, err
	}
	if err := a.verify(server, client, now); err != nil {
		return nil, err
	}
	return json.Marshal([]clientAuthorization{{Keyring: client.doc, Session: &a}})
}
