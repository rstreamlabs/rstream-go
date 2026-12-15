//go:build linux

// See LICENSE file in the project root for license information.

package main

import (
	"flag"
	"os"
	"strings"
	"testing"
)

func TestBenchmarkRejectsUnboundedDatagramTimingBeforeIO(t *testing.T) {
	arguments, commandLine := os.Args, flag.CommandLine
	t.Cleanup(func() { os.Args, flag.CommandLine = arguments, commandLine })
	t.Setenv("RSTREAM_AUTHENTICATION_TOKEN", "fixture-token")
	for _, option := range []string{"--pacing-ms=0", "--pacing-ms=1001", "--drain-seconds=0", "--drain-seconds=31"} {
		t.Run(option, func(t *testing.T) {
			flag.CommandLine = flag.NewFlagSet("benchmark", flag.ContinueOnError)
			os.Args = []string{"benchmark", "--owner=fixture", "--peer=fixture", "--ca=missing-fixture-ca", option}
			if _, err := run(); err == nil || !strings.Contains(err.Error(), "invalid benchmark configuration") {
				t.Fatalf("timing option reached certificate/network I/O: %v", err)
			}
		})
	}
}

func TestRoutingOverridePreservesExplicitValues(t *testing.T) {
	for _, tc := range []struct {
		name             string
		args             []string
		present, enabled bool
	}{
		{"standalone", []string{"--other"}, false, false},
		{"regional", []string{"--cross-region=false"}, true, false},
		{"global", []string{"--cross-region=true"}, true, true},
		{"implicit true", []string{"--cross-region"}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flags := flag.NewFlagSet("transport", flag.ContinueOnError)
			enabled := flags.Bool("cross-region", false, "")
			flags.Bool("other", false, "")
			if err := flags.Parse(tc.args); err != nil {
				t.Fatal(err)
			}
			got := routingOverride(flags, *enabled)
			if (got != nil) != tc.present || got != nil && *got != tc.enabled {
				t.Fatalf("routing override for %q: present=%t, enabled=%t", tc.args, got != nil, got != nil && *got)
			}
		})
	}
}
