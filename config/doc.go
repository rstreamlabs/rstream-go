// See LICENSE file in the project root for license information.

// Package config resolves rstream connection settings for the Go SDK and CLI.
//
// [NewClientFromEnv] reads the environment and saved CLI configuration.
// Use [NewClientFromEnvOptionsContext] to select a named context in
// [ClientEnvOptions] or set a deadline for a regional endpoint lookup.
package config
