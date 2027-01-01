package dht

import (
	"context"
	"net"
	"net/netip"
)

var routers = []string{"router.bittorrent.com:6881", "dht.transmissionbt.com:6881", "router.utorrent.com:6881"}

// Bootstrap da os nos por onde se entra na rede publica.
func Bootstrap(ctx context.Context) []netip.AddrPort {
	all := []netip.AddrPort{}
	for _, router := range routers {
		host, port, _ := net.SplitHostPort(router)
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
		number, _ := net.LookupPort("udp", port)
		if err == nil && len(ips) > 0 {
			all = append(all, netip.AddrPortFrom(ips[0].Unmap(), uint16(number)))
		}
	}
	return all
}
