// Package boutique is static knowledge about the Online Boutique testbed
// shared by the injector (which picks adjacent decoys) and the scorer (which
// reports accuracy per noise variant). It is never given to the investigator.
package boutique

import (
	"slices"
	"sort"
)

// Calls is the static call graph (caller -> callees).
var Calls = map[string][]string{
	"frontend":              {"productcatalogservice", "currencyservice", "cartservice", "checkoutservice", "shippingservice", "recommendationservice", "adservice"},
	"checkoutservice":       {"productcatalogservice", "shippingservice", "paymentservice", "emailservice", "currencyservice", "cartservice"},
	"recommendationservice": {"productcatalogservice"},
	"cartservice":           {"redis-cart"},
}

// Neighbors returns svc's direct callers and callees, sorted.
func Neighbors(svc string) []string {
	set := map[string]bool{}
	for _, c := range Calls[svc] {
		set[c] = true
	}
	for caller, cs := range Calls {
		if slices.Contains(cs, svc) {
			set[caller] = true
		}
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// Adjacent reports whether a and b call one another directly.
func Adjacent(a, b string) bool { return slices.Contains(Neighbors(a), b) }
