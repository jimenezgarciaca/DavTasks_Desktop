package netcheck

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func fixed(addrs ...string) Resolver {
	return func(context.Context, string) ([]netip.Addr, error) {
		var out []netip.Addr
		for _, a := range addrs {
			out = append(out, netip.MustParseAddr(a))
		}
		return out, nil
	}
}

func TestHTTPWarning(t *testing.T) {
	failing := func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("sin DNS") }
	cases := []struct {
		url     string
		res     Resolver
		warning bool
	}{
		{"https://example.com/dav/", failing, false},
		{"http://192.168.1.10:8080/dav/", failing, false},
		{"http://100.64.0.1/dav/", failing, false},
		{"http://[fd7a:115c:a1e0::1]/dav/", failing, false},
		{"http://192.0.2.10/dav/", failing, true},
		{"http://cal.example.com/dav/", fixed("10.0.0.5"), false},
		{"http://cal.example.com/dav/", fixed("10.0.0.5", "192.0.2.1"), true},
		{"http://cal.example.com/dav/", failing, true},
	}
	for _, c := range cases {
		if got := HTTPWarning(c.url, c.res) != ""; got != c.warning {
			t.Errorf("%s: aviso = %v, quiero %v", c.url, got, c.warning)
		}
	}
}
