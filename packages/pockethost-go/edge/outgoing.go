package edge

import (
	"net"
	"net/netip"
)

// outgoingAddrs are the public IPv4 and IPv6 addresses this server's outgoing connections come from ("" when it has
// none), sent in every heartbeat so owners can give them to services that only accept known addresses. Instances
// connect straight from the edge, or through Docker's NAT, so they leave from the same addresses.
func outgoingAddrs() (v4, v6 string) {
	return sourceAddr("udp4", "1.1.1.1:53"), sourceAddr("udp6", "[2606:4700:4700::1111]:53")
}

// sourceAddr is the address the system would connect to dst from. Connecting a UDP socket only picks the route and
// the source address: nothing is sent.
func sourceAddr(network, dst string) string {
	c, err := net.Dial(network, dst)
	if err != nil {
		return "" // no route: this server has no address of this kind
	}
	defer c.Close()
	a, ok := c.LocalAddr().(*net.UDPAddr)
	if !ok {
		return ""
	}
	return publicAddr(a.AddrPort().Addr())
}

// publicAddr is a as text, or "" when it isn't a public address (behind a NAT, the address the world sees is unknown).
func publicAddr(a netip.Addr) string {
	a = a.Unmap().WithZone("")
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return ""
	}
	return a.String()
}
