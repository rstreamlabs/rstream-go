// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rstreamlabs/rstream-go/webtty"
	"github.com/spf13/cobra"
)

func addWebTTYCryptoFlags(cmd *cobra.Command) {
	cmd.Flags().String("keyring", "", "private WebTTY endpoint keyring for authenticated negotiation")
	cmd.Flags().String("key-exchange", "", "post-quantum WebTTY key exchange (preferred, required, disabled)")
	cmd.Flags().String("authentication", "", "post-quantum WebTTY authentication (preferred, required, disabled)")
	cmd.Flags().String("crypto-suites", "", "comma-separated WebTTY suite IDs allowed for new sessions")
}

func webTTYCryptoPolicy(cmd *cobra.Command) (webtty.CryptoPolicy, error) {
	var policy webtty.CryptoPolicy
	for _, rule := range []struct {
		name  string
		value *webtty.PostQuantumPolicy
	}{{"key-exchange", &policy.KeyExchange}, {"authentication", &policy.Authentication}} {
		if value, changed := stringFlagValue(cmd, rule.name); changed {
			if value == "" {
				return policy, fmt.Errorf("--%s cannot be empty", rule.name)
			}
			*rule.value = webtty.PostQuantumPolicy(value)
		}
	}
	if value, changed := stringFlagValue(cmd, "crypto-suites"); changed {
		for _, part := range strings.Split(value, ",") {
			id, err := strconv.ParseUint(part, 10, 32)
			if err != nil || strconv.FormatUint(id, 10) != part {
				return policy, fmt.Errorf("--crypto-suites requires a comma-separated list of suite IDs")
			}
			policy.Suites = append(policy.Suites, webtty.CryptoSuiteID(id))
		}
	}
	return policy, policy.Validate()
}

func webTTYRingPath(cmd *cobra.Command, name string) (string, error) {
	path, _ := cmd.Flags().GetString(name)
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("--%s requires a keyring file", name)
	}
	return expandWebTTYPath(path)
}

func webTTYPrivateRing(cmd *cobra.Command) (*webtty.Keyring, error) {
	if cmd.Flags().Changed("identity-file") || cmd.Flags().Changed("identity") || os.Getenv(webTTYIdentityFileEnv) != "" || os.Getenv(webTTYIdentityEnv) != "" {
		return nil, fmt.Errorf("--keyring cannot be combined with a single endpoint identity")
	}
	path, err := webTTYRingPath(cmd, "keyring")
	if err != nil {
		return nil, err
	}
	ring, err := webtty.LoadKeyring(path)
	if err != nil {
		return nil, err
	}
	if ring.Usage() != webtty.IdentityEndpoint || !ring.Active(time.Now()) {
		return nil, fmt.Errorf("--keyring requires an active WebTTY endpoint")
	}
	return ring, nil
}

func webTTYPublicRing(cmd *cobra.Command, name string) (*webtty.Keyring, error) {
	path, err := webTTYRingPath(cmd, name)
	if err != nil {
		return nil, err
	}
	ring, err := webtty.LoadPublicKeyring(path)
	if err != nil {
		return nil, err
	}
	if ring.Usage() != webtty.IdentityEndpoint || !ring.Active(time.Now()) {
		return nil, fmt.Errorf("--%s requires an active WebTTY endpoint", name)
	}
	return ring, nil
}

func webTTYRingAuthorizer(ring *webtty.Keyring) webtty.AuthorizedClientSigningKeyResolver {
	return func(_ context.Context, id []byte) ([]byte, error) {
		now := time.Now()
		for _, suite := range ring.Suites(now) {
			public, err := ring.PublicFor(suite, now)
			if err != nil {
				return nil, err
			}
			if bytes.Equal(public.SigningKeyID, id) {
				return public.SigningPublicKey, nil
			}
		}
		return nil, nil
	}
}

func webTTYClientRings(cmd *cobra.Command, scope webTTYClientSecurityScope) (webTTYClientCryptoConfig, error) {
	private, err := webTTYPrivateRing(cmd)
	if err != nil {
		return webTTYClientCryptoConfig{}, err
	}
	public, err := webTTYPublicRing(cmd, "known-server-keyring")
	if err != nil {
		return webTTYClientCryptoConfig{}, err
	}
	if scope.HostKeyID != "" && scope.HostKeyID != public.ID() {
		return webTTYClientCryptoConfig{}, fmt.Errorf("WebTTY endpoint does not match the advertised keyring")
	}
	return webTTYClientCryptoConfig{
		Keyrings:            &webtty.ClientKeyrings{Identity: private, Server: public, IncludeClient: true},
		E2ERequired:         true,
		ClientProofRequired: true,
	}, nil
}
