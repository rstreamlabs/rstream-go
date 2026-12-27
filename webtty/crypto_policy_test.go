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

// Exercise every pair of nonempty offers against the independent policy axes.
// Lists specify the expected order for the server order 1 through 9.
func TestCryptoSuitePolicyMatrix(t *testing.T) {
	const (
		prefer  = PostQuantumPreferred
		require = PostQuantumRequired
		disable = PostQuantumDisabled
	)
	matrix := []struct {
		exchange, authentication PostQuantumPolicy
		order                    []CryptoSuiteID
	}{
		{prefer, prefer, []CryptoSuiteID{4, 7, 3, 5, 6, 8, 9, 1, 2}},
		{prefer, require, []CryptoSuiteID{4, 5, 6}},
		{prefer, disable, []CryptoSuiteID{7, 3, 8, 9, 1, 2}},
		{require, prefer, []CryptoSuiteID{4, 7, 3}},
		{require, require, []CryptoSuiteID{4}},
		{require, disable, []CryptoSuiteID{7, 3}},
		{disable, prefer, []CryptoSuiteID{5, 6, 8, 9, 1, 2}},
		{disable, require, []CryptoSuiteID{5, 6}},
		{disable, disable, []CryptoSuiteID{8, 9, 1, 2}},
	}
	offers := make([][]CryptoSuiteID, 1<<len(CryptoSuites()))
	for mask := range offers {
		for id := CryptoSuiteID(1); id <= CryptoSuiteID(len(CryptoSuites())); id++ {
			if mask&(1<<(id-1)) != 0 {
				offers[mask] = append(offers[mask], id)
			}
		}
	}
	for i, server := range offers[1:] {
		for j, client := range offers[1:] {
			common := (i + 1) & (j + 1)
			for _, row := range matrix {
				var want CryptoSuiteID
				for _, id := range row.order {
					if common&(1<<(id-1)) != 0 {
						want = id
						break
					}
				}
				got, err := SelectCryptoSuite(server, client, CryptoPolicy{KeyExchange: row.exchange}, CryptoPolicy{Authentication: row.authentication})
				if got.ID != want || (want == 0 && !errors.Is(err, ErrNoCryptoSuite)) || (want != 0 && err != nil) {
					t.Fatalf("server %v client %v policy %+v: got %d, %v, want %d", server, client, row, got.ID, err, want)
				}
			}
		}
	}
}
