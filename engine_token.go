// See LICENSE file in the project root for license information.

package rstream

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/rstreamlabs/rstream-go/controlplane"
)

// EngineTokenGrant selects the permitted actions and visible fields for one project.
// An enabled list action with no selected fields exposes the fields allowed by server policy.
type EngineTokenGrant struct {
	Guests                                                  *GuestGrant
	ProjectID                                               string
	ListClients, ListTunnels, CreateTunnels, ConnectStreams bool
	ClientFields, TunnelFields                              []string
}

// ApplicationCredentials is a server-held signing identity.
type ApplicationCredentials struct {
	id  string
	key *ecdsa.PrivateKey
}

// NewApplicationCredentials parses a hexadecimal PKCS#8 P-521 application key.
func NewApplicationCredentials(id, secret string) (*ApplicationCredentials, error) {
	key, err := applicationPrivateKey(id, secret)
	if err != nil {
		return nil, err
	}
	if key.Curve != elliptic.P521() {
		return nil, errors.New("application token signing requires a P-521 private key")
	}
	return &ApplicationCredentials{id: id, key: key}, nil
}

func applicationPrivateKey(id, secret string) (*ecdsa.PrivateKey, error) {
	if !validTURNComponent(id) || len(secret) > 16384 {
		return nil, errors.New("invalid application client ID or private key")
	}
	der, err := hex.DecodeString(secret)
	if err != nil {
		return nil, errors.New("application private key must be hexadecimal PKCS8 DER")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, errors.New("invalid application PKCS8 private key")
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("application private key must be an EC key")
	}
	return key, nil
}

var clientGrantFields = strings.Fields("id status user_id workspace_id project_id endpoint cluster_id plan provider region agent channel version os arch protocol_version labels")
var tunnelGrantFields = strings.Fields("client_id user_id workspace_id project_id cluster_id plan provider region status id creation_date name type publish protocol labels geo_ip trusted_ips host hostname port tls_mode tls_alpns tls_min_version tls_ciphers mtls_auth http_cors http_version http_use_tls upstream_tls datagram_guaranteed_delivery token_auth rstream_auth challenge_mode guest_auth")

func grantSelection(enabled bool, fields, allowed []string) (any, error) {
	if len(fields) == 0 {
		return enabled, nil
	}
	if !enabled {
		return nil, errors.New("select inventory fields only for an enabled list action")
	}
	selected := make(map[string]bool, len(fields))
	for _, f := range fields {
		if !slices.Contains(allowed, f) {
			return nil, errors.New("unknown inventory field")
		}
		selected[f] = true
	}
	return map[string]any{"select": selected}, nil
}

// SignToken signs a short-lived Engine token locally.
func (a *ApplicationCredentials) SignToken(grant EngineTokenGrant, lifetime time.Duration) (string, error) {
	if a == nil || a.key == nil {
		return "", errors.New("application credentials are required")
	}
	rights, resources, err := grant.claims(lifetime)
	if err != nil {
		return "", err
	}
	now := time.Now().Unix()
	claims, err := json.Marshal(map[string]any{"type": "app", "clientId": a.id, "iat": now, "exp": now + int64(lifetime/time.Second), "permissions": rights, "resources": resources})
	if err != nil {
		return "", err
	}
	return signES512(a.key, claims)
}

// EngineTokenIssuer issues project grants using one backend identity.
// Use config.NewEngineTokenIssuerFromEnv to select the identity from configuration.
type EngineTokenIssuer struct {
	Application  *ApplicationCredentials
	ControlPlane *controlplane.Client
}

// CreateToken signs locally with an application key or delegates the same
// grant to a managed client. A failed operation never switches identities.
func (issuer EngineTokenIssuer) CreateToken(ctx context.Context, grant EngineTokenGrant, lifetime time.Duration) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if (issuer.Application == nil) == (issuer.ControlPlane == nil) {
		return "", errors.New("configure one application key or managed client")
	}
	if issuer.Application != nil {
		return issuer.Application.SignToken(grant, lifetime)
	}
	rights, resources, err := grant.claims(lifetime)
	if err != nil {
		return "", err
	}
	seconds := int(lifetime / time.Second)
	result, err := issuer.ControlPlane.CreateToken(ctx, controlplane.CreateTokenRequest{Permissions: &rights, Resources: &resources, ExpiresIn: &seconds})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(result.Token) == "" {
		return "", errors.New("token issuance returned an empty token")
	}
	return result.Token, nil
}

func (grant EngineTokenGrant) claims(lifetime time.Duration) ([]string, json.RawMessage, error) {
	if !validTURNComponent(grant.ProjectID) || lifetime < time.Second || lifetime > time.Hour || lifetime%time.Second != 0 {
		return nil, nil, errors.New("invalid project ID or token lifetime")
	}
	rights := make([]string, 0, 3)
	if grant.ListClients || grant.ListTunnels {
		rights = append(rights, "tunnels.resources.read-only")
	}
	if grant.CreateTunnels {
		rights = append(rights, "tunnels.tunnels.create-delete")
	}
	if grant.ConnectStreams {
		rights = append(rights, "tunnels.streams.create-delete")
	}
	if len(rights) == 0 {
		return nil, nil, errors.New("select at least one Engine action")
	}
	clients, err := grantSelection(grant.ListClients, grant.ClientFields, clientGrantFields)
	if err != nil {
		return nil, nil, err
	}
	list, err := grantSelection(grant.ListTunnels, grant.TunnelFields, tunnelGrantFields)
	if err != nil {
		return nil, nil, err
	}
	tunnels := map[string]any{"list": list}
	if grant.CreateTunnels {
		tunnels["create"] = true
		if grant.Guests != nil {
			rule, err := grant.Guests.scope()
			if err != nil {
				return nil, nil, err
			}
			tunnels["create"] = rule
		}
	} else if grant.Guests != nil {
		return nil, nil, errors.New("guest grants require tunnel creation")
	}
	if grant.ConnectStreams {
		tunnels["connect"] = true
	}
	scopes := map[string]any{"clients": map[string]any{"list": clients}, "tunnels": tunnels}
	resources := map[string]any{"tunnels": map[string]any{"projects": []string{grant.ProjectID}, "scopes": scopes}}
	raw, err := json.Marshal(resources)
	return rights, raw, err
}

func signES512(key *ecdsa.PrivateKey, claims []byte) (string, error) {
	message := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES512","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha512.Sum512([]byte(message))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 132)
	r.FillBytes(signature[:66])
	s.FillBytes(signature[66:])
	return message + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
