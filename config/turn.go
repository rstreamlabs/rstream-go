// See LICENSE file in the project root for license information.

package config

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/rstreamlabs/rstream-go"
)

type TURNCredentialsEnvOptions struct {
	Client          *rstream.Client
	ConfigPath      string
	APIURL          string
	Context         string
	Token           string
	ProjectID       string
	ProjectEndpoint string
	// Deprecated: use TURNDomain and TURNRealm when the relay host and authentication realm may differ.
	ClusterDomain string
	TURNDomain    string
	TURNRealm     string
	TURNPort      int
	TURNSPort     int
	TTL           time.Duration
	Mode          *rstream.TURNCredentialMode
}

func CreateTURNCredentialsFromEnv(
	ctx context.Context,
	opts ...TURNCredentialsEnvOptions,
) (*rstream.TURNCredentials, error) {
	if len(opts) > 1 {
		return nil, errors.New("at most one TURN credentials options value is allowed")
	}
	var resolvedOpts TURNCredentialsEnvOptions
	if len(opts) == 1 {
		resolvedOpts = opts[0]
	}
	resolvedMode := resolvedOpts.Mode
	if resolvedMode != nil && *resolvedMode == rstream.TURNCredentialModeAuto {
		resolvedMode = nil
	}
	resolution, err := ResolveFromEnv(ClientEnvOptions{
		ConfigPath:   resolvedOpts.ConfigPath,
		APIURL:       resolvedOpts.APIURL,
		Context:      resolvedOpts.Context,
		Token:        resolvedOpts.Token,
		RequireToken: true,
	})
	if err != nil {
		return nil, err
	}
	projectEndpoint := strings.TrimSpace(resolvedOpts.ProjectEndpoint)
	legacyDomain := strings.TrimSpace(resolvedOpts.ClusterDomain)
	turnDomain := strings.TrimSpace(resolvedOpts.TURNDomain)
	if turnDomain == "" {
		turnDomain = legacyDomain
	}
	turnRealm := strings.TrimSpace(resolvedOpts.TURNRealm)
	if turnRealm == "" {
		turnRealm = legacyDomain
	}
	turnPort := resolvedOpts.TURNPort
	turnsPort := resolvedOpts.TURNSPort
	if resolution.Resolved.Context != nil {
		configured := resolution.Resolved.Context
		if projectEndpoint == "" {
			projectEndpoint = strings.TrimSpace(configured.ProjectEndpoint)
		}
		if projectEndpoint != "" && projectEndpoint == strings.TrimSpace(configured.ProjectEndpoint) {
			if turnDomain == "" {
				turnDomain = strings.TrimSpace(configured.TURNDomain)
			}
			if turnRealm == "" {
				turnRealm = strings.TrimSpace(configured.TURNRealm)
			}
			if turnPort == 0 {
				turnPort = configured.TURNPort
			}
			if turnsPort == 0 {
				turnsPort = configured.TURNSPort
			}
		}
	}
	if turnDomain == "" && projectEndpoint != "" && resolution.Resolved.Engine != "" {
		turnDomain, err = clusterDomainFromEngine(projectEndpoint, resolution.Resolved.Engine)
		if err != nil && resolvedOpts.Mode != nil && *resolvedOpts.Mode == rstream.TURNCredentialModePAT {
			return nil, err
		}
	}
	client := resolvedOpts.Client
	if client == nil && resolution.Resolved.Engine != "" && (resolvedMode == nil || *resolvedMode == rstream.TURNCredentialModeEngine) {
		client, err = NewClientFromResolved(resolution.Resolved)
		if err != nil {
			return nil, err
		}
		defer client.Close()
	}
	if resolution.Resolved.HasMTLS() && client == nil {
		return nil, errors.New("an Engine address is required for certificate TURN issuance")
	}
	apiURL := resolution.Resolved.APIURL
	// A cached endpoint alone does not bind an Engine bearer to the default API.
	if resolvedMode == nil && client != nil && strings.TrimSpace(resolvedOpts.APIURL) == "" {
		env := ReadEnv()
		selected := resolution.Resolved.Context
		if env.APIURL == "" && (env.Token != "" || resolvedOpts.Token != "" || selected == nil || selected.APIURL == "") {
			apiURL = ""
		}
	}
	return rstream.CreateTURNCredentials(ctx, rstream.CreateTURNCredentialsOptions{
		Client:              client,
		APIURL:              apiURL,
		Token:               resolution.Resolved.Token,
		ProjectID:           strings.TrimSpace(resolvedOpts.ProjectID),
		ProjectEndpoint:     projectEndpoint,
		TURNDomain:          turnDomain,
		TURNRealm:           turnRealm,
		TURNPort:            turnPort,
		TURNSPort:           turnsPort,
		TTL:                 resolvedOpts.TTL,
		Mode:                resolvedMode,
		ControlPlaneHeaders: resolution.Resolved.ControlPlaneHeaders,
	})
}

func clusterDomainFromEngine(projectEndpoint, engine string) (string, error) {
	host, _, err := net.SplitHostPort(strings.TrimSpace(engine))
	if err != nil {
		return "", errors.New("failed to derive the cluster domain from the engine address")
	}
	prefix := strings.TrimSpace(projectEndpoint) + "."
	if !strings.HasPrefix(host, prefix) {
		return "", errors.New("failed to derive the cluster domain from the engine address")
	}
	clusterDomain := strings.TrimPrefix(host, prefix)
	if clusterDomain == "" {
		return "", errors.New("failed to derive the cluster domain from the engine address")
	}
	return clusterDomain, nil
}
