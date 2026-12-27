package appenv

import (
	"net"
)

// DetectLANNetwork returns the network of the interface that leads to the internet, in
// CIDR notation. It mirrors detect_lan_network.sh.
func DetectLANNetwork() string {
	const unknown = "192.168.1.0/24"
	// Nothing is sent: this only has the system pick the address it would use.
	conn, err := net.Dial("udp4", "1.0.0.0:80")
	if err != nil {
		return unknown
	}
	defer func() { _ = conn.Close() }()
	local, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return unknown
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return unknown
	}
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.Equal(local.IP) {
			return (&net.IPNet{IP: n.IP.Mask(n.Mask), Mask: n.Mask}).String()
		}
	}
	return unknown
}
