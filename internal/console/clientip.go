package console

import (
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
)

// SameMachine reports whether ip is an address of the machine DS2 runs on, as that of a
// browser or SSH client on it is. Behind a proxy, another machine's can look like one.
func SameMachine(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap().WithZone("")
	if addr.IsLoopback() {
		return true
	}
	own, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range own {
		if n, ok := a.(*net.IPNet); ok {
			if o, ok := netip.AddrFromSlice(n.IP); ok && o.Unmap() == addr {
				return true
			}
		}
	}
	return false
}

// fileLinkBlocks counts the open sessions that a link to one of this machine's files is
// no use in.
var fileLinkBlocks atomic.Int32

// BlockFileLinks keeps links to files out of text until unblock is called, for a
// session whose client is on another machine. That's for every session of this process:
// a log line is made once and shown in all their panels.
func BlockFileLinks() (unblock func()) {
	fileLinkBlocks.Add(1)
	return sync.OnceFunc(func() { fileLinkBlocks.Add(-1) })
}
