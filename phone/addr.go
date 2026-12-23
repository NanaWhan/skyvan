package phone

import (
	"net"
	"sort"

	"skyvan/transfer"
)

// Addresses lists this computer's private network addresses, likeliest first.
func Addresses() []string {
	first := transfer.LocalIP()
	var out []string
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				out = append(out, n.IP.String())
			}
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a] == first && out[b] != first })
	return out
}
