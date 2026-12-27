// See LICENSE file in the project root for license information.

package cmd

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rstreamlabs/rstream-go/webtty"
	"github.com/spf13/cobra"
)

func newWebTTYKeyringCommand() *cobra.Command {
	group := &cobra.Command{
		Use:          "keyring",
		Short:        "Manage versioned WebTTY endpoint keys",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
	}
	for _, op := range []struct{ name, short string }{
		{"create", "Create a private keyring in a new file"},
		{"import", "Import a version 1 endpoint identity into a new keyring"},
		{"accept", "Verify and install a signed public history update"},
		{"add-signer", "Add an independent classical ECDSA session signer"},
		{"add-recipient", "Add an envelope algorithm"},
		{"rotate-key", "Replace a single key and retain archive access"},
		{"revoke-key", "Remove a secondary signer or erase a recipient from this keyring"},
		{"rotate", "Authorize a new generation and retain archive keys"},
		{"revoke", "Sign a terminal revocation of this keyring"},
		{"public", "Export the public history for enrollment or updates"},
		{"fingerprint", "Print the fingerprint of the current public history"},
	} {
		cmd := &cobra.Command{Use: op.name, Short: op.short, Args: cobra.NoArgs, SilenceUsage: true, RunE: runWebTTYKeyring}
		if op.name == "accept" {
			cmd.Flags().String("file", "", "trusted public keyring file")
			cmd.Flags().String("source", "", "candidate public keyring file")
			cmd.Flags().String("expect", "", "trusted fingerprint of the current generation")
		} else {
			cmd.Flags().String("file", "", "private keyring file")
		}
		switch op.name {
		case "add-recipient":
			cmd.Flags().String("encryption", "", "encryption key algorithm to add")
		case "add-signer":
			cmd.Flags().String("signature", "ecdsa-p384-sha384", "session signing algorithm (ecdsa-p384-sha384, ecdsa-p256-sha256)")
		case "rotate-key", "revoke-key":
			cmd.Flags().String("key-id", "", "public key ID to change")
		case "create", "rotate":
			cmd.Flags().StringSlice("signing", nil, "signing algorithms, primary first (mldsa65-ecdsa-p384-sha512, ecdsa-p384-sha384, ecdsa-p256-sha256)")
			cmd.Flags().StringSlice("encryption", nil, "encryption key algorithms for the new generation")
		case "import":
			cmd.Flags().String("source", "", "existing private endpoint identity file")
		}
		if op.name == "create" || op.name == "import" || op.name == "rotate" {
			cmd.Flags().Duration("valid-for", 0, "validity of the new generation, for example 8760h")
		}
		switch op.name {
		case "rotate", "revoke", "add-signer", "add-recipient", "rotate-key", "revoke-key":
			cmd.Flags().String("expect", "", "trusted fingerprint of the current generation")
		}
		group.AddCommand(cmd)
	}
	grant := &cobra.Command{
		Use: "approve-session", Short: "Approve a temporary X-Wing session with a trusted workspace signer",
		Args: cobra.NoArgs, SilenceUsage: true, RunE: runWebTTYSessionApproval,
	}
	grant.Flags().String("workspace-id", "", "workspace of the approving device")
	grant.Flags().String("server", "", "verified server public history")
	grant.Flags().String("client", "", "verified client public history")
	grant.Flags().String("server-fingerprint", "", "trusted server history fingerprint")
	grant.Flags().String("client-fingerprint", "", "trusted client history fingerprint")
	grant.Flags().Duration("valid-for", 5*time.Minute, "new session admission window (maximum 15m)")
	group.AddCommand(grant)
	return group
}

func runWebTTYKeyring(cmd *cobra.Command, _ []string) error {
	path, _ := cmd.Flags().GetString("file")
	if strings.TrimSpace(path) == "" {
		return errors.New("--file is required")
	}
	if cmd.Name() == "accept" {
		source, _ := cmd.Flags().GetString("source")
		expected, _ := cmd.Flags().GetString("expect")
		if source == "" || expected == "" {
			return errors.New("--source and --expect are required")
		}
		candidate, err := webtty.LoadPublicKeyring(source)
		if err != nil {
			return err
		}
		data, err := candidate.PublicJSON()
		if err != nil {
			return err
		}
		next, err := webtty.UpdatePublicKeyring(path, expected, data, time.Now())
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), next.Fingerprint())
		return err
	}
	var current *webtty.Keyring
	var err error
	if cmd.Name() != "create" && cmd.Name() != "import" {
		current, err = webtty.LoadKeyring(path)
		if err != nil {
			return err
		}
		if current.Usage() != webtty.IdentityEndpoint {
			return errors.New("expected a WebTTY endpoint keyring")
		}
	}
	switch cmd.Name() {
	case "fingerprint":
		_, err = fmt.Fprintln(cmd.OutOrStdout(), current.Fingerprint())
		return err
	case "public":
		data, err := current.PublicJSON()
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), string(data))
		return err
	}
	expected := ""
	if current != nil {
		expected, _ = cmd.Flags().GetString("expect")
		if expected == "" || current.Fingerprint() != expected {
			return errors.New("--expect must match the current WebTTY keyring fingerprint")
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	next, err := newWebTTYKeyringRevision(cmd, current, now)
	if err != nil {
		return err
	}
	if err := webtty.SaveKeyring(path, next, expected); err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), next.Fingerprint())
	return err
}

func newWebTTYKeyringRevision(cmd *cobra.Command, current *webtty.Keyring, now time.Time) (*webtty.Keyring, error) {
	switch cmd.Name() {
	case "add-signer":
		algorithm, _ := cmd.Flags().GetString("signature")
		suite, err := webTTYSignatureAlgorithm(algorithm)
		if err != nil {
			return nil, err
		}
		return current.AddSessionSignerForSuite(suite, now)
	case "add-recipient":
		name, _ := cmd.Flags().GetString("encryption")
		if name == "" {
			return nil, errors.New("--encryption is required")
		}
		suite, err := webtty.WebTTYKeyEnvelopeSuiteForAlgorithm(name)
		if err != nil {
			return nil, err
		}
		return current.AddRecipient(suite, now)
	case "rotate-key", "revoke-key":
		id, _ := cmd.Flags().GetString("key-id")
		if id == "" {
			return nil, errors.New("--key-id is required")
		}
		if cmd.Name() == "rotate-key" {
			return current.RotateKey(id, now)
		}
		return current.RevokeKey(id, now)
	case "revoke":
		return current.Revoke(now)
	}
	validity, _ := cmd.Flags().GetDuration("valid-for")
	if validity < time.Second || validity%time.Second != 0 {
		return nil, errors.New("--valid-for must be a positive whole number of seconds")
	}
	options := webtty.KeyringOptions{Usage: webtty.IdentityEndpoint, NotBefore: now, NotAfter: now.Add(validity)}
	if cmd.Name() == "import" {
		source, _ := cmd.Flags().GetString("source")
		if strings.TrimSpace(source) == "" {
			return nil, errors.New("--source is required")
		}
		identity, err := webtty.LoadWebTTYEndpointIdentityFile(source)
		if err != nil {
			return nil, err
		}
		return webtty.ImportKeyring(*identity, options.Usage, options.NotBefore, options.NotAfter)
	}
	if cmd.Flags().Changed("signing") {
		signing, err := cmd.Flags().GetStringSlice("signing")
		if err != nil || len(signing) == 0 {
			return nil, errors.New("--signing must specify at least one signing algorithm")
		}
		for _, algorithm := range signing {
			signature, err := webTTYSignatureAlgorithm(algorithm)
			if err != nil {
				return nil, err
			}
			options.Signing = append(options.Signing, signature)
		}
	}
	algorithms, _ := cmd.Flags().GetStringSlice("encryption")
	if len(algorithms) == 0 && (cmd.Flags().Changed("encryption") || current != nil) {
		return nil, errors.New("--encryption must specify at least one key algorithm")
	}
	for _, algorithm := range algorithms {
		suite, err := webtty.WebTTYKeyEnvelopeSuiteForAlgorithm(algorithm)
		if err != nil {
			return nil, err
		}
		options.Encryption = append(options.Encryption, suite)
	}
	if current != nil {
		return current.Rotate(options)
	}
	return webtty.GenerateKeyring(options)
}

func runWebTTYSessionApproval(cmd *cobra.Command, _ []string) error {
	workspace, _ := cmd.Flags().GetString("workspace-id")
	validity, _ := cmd.Flags().GetDuration("valid-for")
	if workspace == "" || validity < time.Second || validity > 15*time.Minute || validity%time.Second != 0 {
		return errors.New("an active workspace and a valid session approval window are required")
	}
	load := func(name string) (*webtty.Keyring, error) {
		ring, err := webTTYPublicRing(cmd, name)
		if err != nil {
			return nil, err
		}
		pin, _ := cmd.Flags().GetString(name + "-fingerprint")
		if pin != ring.Fingerprint() {
			return nil, fmt.Errorf("unverified %s history", name)
		}
		return ring, nil
	}
	server, err := load("server")
	if err != nil {
		return err
	}
	peer, err := load("client")
	if err != nil {
		return err
	}
	runtime, err := resolveControlPlane(cmd, true)
	if err != nil {
		return err
	}
	trust, err := workspaceTrustedDeviceForServerTrust(cmd.Context(), newRuntimeControlPlaneClient(runtime.Resolved), workspace)
	if err != nil {
		return err
	}
	if !trust.device.hybrid() || trust.bundle == nil || trust.bundle.CryptoSuite != workspaceHybridSuite || trust.device.WorkspaceID != workspace {
		return errors.New("a trusted hybrid workspace device is required")
	}
	if err := validateWorkspacePrivateBundle(trust.bundle, trust.envelope.KeysetID); err != nil {
		return err
	}
	signer, err := workspaceBundleSigner(trust.bundle)
	if err != nil {
		return err
	}
	authority, err := webtty.DecodeE2EKeyMaterial(trust.bundle.PublicSigningKey, 0, "workspace signing authority")
	if err != nil {
		return err
	}
	data, err := webtty.IssueSessionApproval(server, peer, authority, signer, time.Now(), validity)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "Workspace signing key ID:", webtty.EncodeE2EKeyMaterial(webtty.WebTTYSigningKeyID(authority))); err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), string(data))
	return err
}
