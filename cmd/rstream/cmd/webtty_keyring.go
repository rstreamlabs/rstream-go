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
		{"rotate", "Authorize a new generation and retain archive keys"},
		{"revoke", "Sign a terminal revocation of this keyring"},
		{"public", "Export the public history for enrollment or updates"},
		{"fingerprint", "Print the fingerprint of the current public history"},
	} {
		cmd := &cobra.Command{Use: op.name, Short: op.short, Args: cobra.NoArgs, SilenceUsage: true, RunE: runWebTTYKeyring}
		cmd.Flags().String("file", "", "private keyring file")
		switch op.name {
		case "create", "rotate":
			cmd.Flags().StringSlice("signing", nil, "signing algorithms, primary first (mldsa65-ecdsa-p384-sha512, ecdsa-p256-sha256)")
			cmd.Flags().StringSlice("encryption", nil, "encryption key algorithms for the new generation")
		case "import":
			cmd.Flags().String("source", "", "existing private endpoint identity file")
		}
		if op.name == "create" || op.name == "import" || op.name == "rotate" {
			cmd.Flags().Duration("valid-for", 0, "validity of the new generation, for example 8760h")
		}
		if op.name == "rotate" || op.name == "revoke" {
			cmd.Flags().String("expect", "", "trusted fingerprint of the current generation")
		}
		group.AddCommand(cmd)
	}
	return group
}

func runWebTTYKeyring(cmd *cobra.Command, _ []string) error {
	path, _ := cmd.Flags().GetString("file")
	if strings.TrimSpace(path) == "" {
		return errors.New("--file is required")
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
	if cmd.Name() == "revoke" {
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
