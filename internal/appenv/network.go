package appenv

import (
	"net"
)

// lanInterface returns this computer's address on the interface that leads to the
// internet, with its network. nil if there's none.
func lanInterface() *net.IPNet {
	// Nothing is sent: this only has the system pick the address it would use.
	conn, err := net.Dial("udp4", "1.0.0.0:80")
	if err != nil {
		return nil
	}
	defer func() { _ = conn.Close() }()
	local, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return nil
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.Equal(local.IP) {
			return n
		}
	}
	return nil
}

// DetectLANNetwork returns the network of the interface that leads to the internet, in
// CIDR notation. It mirrors detect_lan_network.sh.
func DetectLANNetwork() string {
	n := lanInterface()
	if n == nil {
		return "192.168.1.0/24"
	}
	return (&net.IPNet{IP: n.IP.Mask(n.Mask), Mask: n.Mask}).String()
}

// DetectLANAddress returns this computer's address on that interface, "" if there's none
// or it's a public one, as on a rented server.
func DetectLANAddress() string {
	n := lanInterface()
	if n == nil || !n.IP.IsPrivate() {
		return ""
	}
	return n.IP.String()
}
