// Package netcheck decide si una dirección apunta a una red privada.
package netcheck

import (
	"context"
	"net"
	"net/netip"
	"net/url"
	"time"
)

var private = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"), // CGNAT, el rango que usa Tailscale
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("fc00::/7"), // ULA, incluido el de Tailscale
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("::1/128"),
}

// IsPrivateAddr indica si la IP pertenece a una red privada.
func IsPrivateAddr(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range private {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// Resolver permite sustituir la resolución de nombres en las pruebas.
type Resolver func(ctx context.Context, host string) ([]netip.Addr, error)

// DefaultResolver usa el resolutor del sistema.
func DefaultResolver(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// HTTPWarning devuelve un aviso si la dirección usa http:// y el servidor no
// está en una red privada (o no se puede comprobar). Con https:// no hay aviso.
func HTTPWarning(raw string, resolve Resolver) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" {
		return ""
	}
	host := u.Hostname()
	if a, err := netip.ParseAddr(host); err == nil {
		if IsPrivateAddr(a) {
			return ""
		}
		return warning
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, err := resolve(ctx, host)
	if err != nil || len(addrs) == 0 {
		return "No se ha podido comprobar si el servidor está en una red privada. Con http:// la contraseña viaja sin cifrar."
	}
	for _, a := range addrs {
		if !IsPrivateAddr(a) {
			return warning
		}
	}
	return ""
}

const warning = "El servidor no está en una red privada y la dirección usa http://: la contraseña y los datos viajarían sin cifrar. Use https://."
