// See LICENSE file in the project root for license information.

package rstream

import "testing"

// Characterize the current policy independently of Gorilla's environment cache.
func TestEngineProxySelection(t *testing.T) {
	const h = "http://127.0.0.1:18080"
	const s = "socks5h://127.0.0.1:11080"
	const engine = "engine.invalid:443"
	for _, tc := range []struct {
		name                                                                   string
		enabled                                                                bool
		explicit, httpEnv, httpsEnv, all, exclude, target, wantHTTP, wantSOCKS string
	}{
		{"OptInRequired", false, "", h, h, s, "", engine, "", ""},
		{"HTTPSBeforeAll", true, "", "", h, s, "", engine, h, ""},
		{"HTTPOnly", true, "", h, "", "", "", engine, "", ""},
		{"AllFallback", true, "", "", "", s, "", engine, "", s},
		{"NoProxyBoth", true, "", "", h, s, "engine.invalid", engine, "", ""},
		{"ExplicitWins", true, h, "", s, s, "engine.invalid", engine, h, ""},
		{"IPv6CIDR", true, "", "", h, s, "2001:db8::/32", "[2001:db8::1]:443", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, key := range []string{"http_proxy", "https_proxy", "all_proxy", "no_proxy", "REQUEST_METHOD"} {
				t.Setenv(key, "")
			}
			t.Setenv("HTTP_PROXY", tc.httpEnv)
			t.Setenv("HTTPS_PROXY", tc.httpsEnv)
			t.Setenv("ALL_PROXY", tc.all)
			t.Setenv("NO_PROXY", tc.exclude)
			gotHTTP, gotSOCKS, err := effectiveProxyURLs(tc.explicit, "", &tc.enabled, tc.target)
			if err != nil || gotHTTP != tc.wantHTTP || gotSOCKS != tc.wantSOCKS {
				t.Fatalf("HTTP=%q SOCKS=%q err=%v; want HTTP=%q SOCKS=%q", gotHTTP, gotSOCKS, err, tc.wantHTTP, tc.wantSOCKS)
			}
		})
	}
}
