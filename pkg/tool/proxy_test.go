package tool

import "testing"

func TestProxyResolution(t *testing.T) {
	// unset: no flag, no env → direct
	if got := (Config{}).ProxyAddr(); got != "" {
		t.Errorf("unset = %q, want empty", got)
	}
	// env fallback: HTTPS_PROXY first, then ALL_PROXY
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:8080")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:9050")
	if got := (Config{}).ProxyAddr(); got != "http://127.0.0.1:8080" {
		t.Errorf("HTTPS_PROXY fallback = %q", got)
	}
	// explicit empty flag forces direct even with env set
	if got := (Config{ProxySet: true}).ProxyAddr(); got != "" {
		t.Errorf("forced direct = %q, want empty", got)
	}
	// explicit flag wins over env
	if got := (Config{ProxySet: true, Proxy: "http://127.0.0.1:9090"}).ProxyAddr(); got != "http://127.0.0.1:9090" {
		t.Errorf("flag override = %q", got)
	}
}
