// Package aggregator merges and deduplicates URL lists (phase 6), the
// sstk aggregator slot specialized to URLs.
package aggregator

import (
	"sort"
	"strconv"
	"strings"

	"github.com/dkadev/topo/pkg/tool"
)

// Merge unions the lists, drops empty lines and duplicates, and returns the
// URLs version-sorted (`sort -uV`).
func Merge(lists ...[]string) []string {
	seen := make(map[string]struct{})
	var urls []string
	for _, list := range lists {
		for _, u := range list {
			u = strings.TrimSpace(u)
			if u == "" {
				continue
			}
			if _, dup := seen[u]; dup {
				continue
			}
			seen[u] = struct{}{}
			urls = append(urls, u)
		}
	}
	sort.Slice(urls, func(i, j int) bool { return versionLess(urls[i], urls[j]) })
	return urls
}

// ExtractJS returns the URLs that point at .js files, keeping query strings
// (shell grep -iE '\.js($|\?)').
func ExtractJS(urls []string) []string {
	var js []string
	for _, u := range urls {
		if tool.IsJSURL(u) {
			js = append(js, u)
		}
	}
	return js
}

// versionLess compares strings the way `sort -V` does: runs of digits
// compare numerically, everything else byte-wise.
// ponytail: chunked approximation of sort -V; exact GNU semantics only
// differ on pathological mixed zero-padded input.
func versionLess(a, b string) bool {
	ai, bi := 0, 0
	for ai < len(a) && bi < len(b) {
		ad, bd := isDigit(a[ai]), isDigit(b[bi])
		switch {
		case ad && bd:
			ae, be := digits(a, ai), digits(b, bi)
			an, _ := strconv.Atoi(a[ai:ae])
			bn, _ := strconv.Atoi(b[bi:be])
			if an != bn {
				return an < bn
			}
			ai, bi = ae, be
		case ad != bd:
			return a[ai] < b[bi]
		default:
			if a[ai] != b[bi] {
				return a[ai] < b[bi]
			}
			ai, bi = ai+1, bi+1
		}
	}
	return len(a)-ai < len(b)-bi
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func digits(s string, i int) int {
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	return i
}
