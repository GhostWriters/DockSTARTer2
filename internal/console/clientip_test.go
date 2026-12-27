package console

import (
	"net"
	"testing"
)

func TestSameMachine(t *testing.T) {
	tests := map[string]bool{
		"127.0.0.1":        true,
		"::1":              true,
		"::ffff:127.0.0.1": true,
		"203.0.113.5":      false, // TEST-NET-3
		"local":            false,
		"":                 false,
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			tests[n.IP.String()] = true
			if n.IP.IsLinkLocalUnicast() && n.IP.To4() == nil {
				tests[n.IP.String()+"%eth0"] = true
			}
		}
	}
	for ip, want := range tests {
		if got := SameMachine(ip); got != want {
			t.Errorf("SameMachine(%q) = %v, want %v", ip, got, want)
		}
	}
}

func TestBlockFileLinks(t *testing.T) {
	path := nativePath("home", "me", ".env")
	check := func(want bool) {
		t.Helper()
		for _, text := range []string{FormatFilePath(path), FormatFileName(".env", path)} {
			if !contains(text, ".env") || contains(text, "file://") != want {
				t.Errorf("%q: want its link to be there: %v", text, want)
			}
		}
	}
	check(true)
	first, second := BlockFileLinks(), BlockFileLinks()
	check(false)
	first()
	first()
	check(false)
	second()
	check(true)
}
