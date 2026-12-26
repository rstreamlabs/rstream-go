//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package webtty

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestCryptoSuiteSelection(t *testing.T) {
	data, err := os.ReadFile("testdata/crypto-selection-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name           string
		Server, Client []CryptoSuiteID
		Policies       []CryptoPolicy
		Selected       CryptoSuiteID
		Error          string
	}
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("read selection vectors: %v", err)
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			got, err := SelectCryptoSuite(tc.Server, tc.Client, tc.Policies...)
			want, ok := map[string]error{"": nil, "invalid": ErrInvalidCryptoPolicy, "no-match": ErrNoCryptoSuite}[tc.Error]
			if !ok || !errors.Is(err, want) || got.ID != tc.Selected || err == nil && got.ID == 0 {
				t.Fatalf("got %d, %v, want %d, %v", got.ID, err, tc.Selected, want)
			}
		})
	}
}

func TestCryptoSuiteCatalogue(t *testing.T) {
	seen := map[CryptoSuiteID]bool{}
	for _, s := range CryptoSuites() {
		if s.ID == 0 || seen[s.ID] {
			t.Fatalf("invalid suite ID %d", s.ID)
		}
		seen[s.ID] = true
		if err := validateSupportedKeyEnvelopeSuite(s.KeyEnvelope); err != nil {
			t.Fatal(err)
		}
		got, err := SelectCryptoSuite([]CryptoSuiteID{s.ID}, []CryptoSuiteID{s.ID})
		if err != nil || got != s {
			t.Fatalf("suite %d: %v, %v", s.ID, got, err)
		}
	}
}
