package connector

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// Cloud-Metadaten-Adressen außerhalb von link-local.
var blockedAddrs = map[netip.Addr]bool{
	netip.MustParseAddr("fd00:ec2::254"):   true, // AWS (IPv6)
	netip.MustParseAddr("100.100.100.200"): true, // Alibaba Cloud
}

// checkOutboundAddr lehnt Ziele ab, die für Connectoren/Webhooks nie sinnvoll
// sind. Geprüft wird die aufgelöste IP beim Verbinden (greift damit auch bei
// Redirects und DNS-Rebinding). Private Netze bleiben erlaubt: Quellsysteme
// stehen typischerweise im internen Netz (siehe docs/GAPS.md G-13).
func checkOutboundAddr(address string) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("Zieladresse nicht prüfbar: %w", err)
	}
	ip := ap.Addr().Unmap().WithZone("")
	if ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() || blockedAddrs[ip] {
		return fmt.Errorf("Zieladresse %s ist nicht erlaubt", ip)
	}
	return nil
}

var outboundTransport = func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	d := &net.Dialer{
		Timeout: 10 * time.Second, KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error { return checkOutboundAddr(address) },
	}
	t.DialContext = d.DialContext
	return t
}()

// HTTPClient ist der Client für alle vom Mandanten konfigurierten Ziele.
func HTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: outboundTransport}
}
