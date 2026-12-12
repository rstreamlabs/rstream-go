// See LICENSE file in the project root for license information.

package config

import (
	"errors"
	"net/url"
	"os"
	"strings"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/controlplane"
)

// NewEngineTokenIssuerFromEnv resolves a signing key or a managed bearer.
// An Engine-only bearer must never be sent to a default Control plane URL.
func NewEngineTokenIssuerFromEnv() (*rstream.EngineTokenIssuer, error) {
	env := ReadEnv()
	id, hasID := os.LookupEnv("RSTREAM_CLIENT_ID")
	secret, hasSecret := os.LookupEnv("RSTREAM_CLIENT_SECRET")
	if hasID || hasSecret {
		if id == "" || secret == "" {
			return nil, errors.New("set both RSTREAM_CLIENT_ID and RSTREAM_CLIENT_SECRET")
		}
		if env.Token != "" || env.MTLSCert != "" || env.MTLSKey != "" {
			return nil, errors.New("use one backend identity")
		}
		app, err := rstream.NewApplicationCredentials(id, secret)
		if err != nil {
			return nil, err
		}
		return &rstream.EngineTokenIssuer{Application: app}, nil
	}
	selection, err := ResolveFromEnv(ClientEnvOptions{RequireToken: true})
	if err != nil {
		return nil, err
	}
	r := selection.Resolved
	if r.HasMTLS() || r.Token == "" {
		return nil, errors.New("token issuance requires an application key or a managed bearer")
	}
	if env.APIURL == "" && (env.Token != "" || r.Context == nil || strings.TrimSpace(r.Context.APIURL) == "") {
		return nil, errors.New("set RSTREAM_API_URL for the bearer authorized to delegate")
	}
	api, err := url.Parse(r.APIURL)
	if err != nil || api.Scheme != "https" || api.Hostname() == "" || api.User != nil || api.RawQuery != "" || api.Fragment != "" {
		return nil, errors.New("token issuance requires an HTTPS API URL")
	}
	client := controlplane.NewClient(r.APIURL, r.Token, controlplane.WithHeaders(r.ControlPlaneHeaders))
	return &rstream.EngineTokenIssuer{ControlPlane: client}, nil
}
