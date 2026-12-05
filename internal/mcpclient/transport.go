package mcpclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// reservedRanges lists the address blocks a generic MCP server must never
// reach. They cover cloud metadata endpoints, carrier-grade NAT, benchmark
// networks, NAT64 translation and the "this network" block.
var reservedRanges = []string{
	"100.64.0.0/10",
	"198.18.0.0/15",
	"64:ff9b::/96",
	"0.0.0.0/8",
}

// reservedBlocks holds the parsed form of reservedRanges.
var reservedBlocks = parseRanges(reservedRanges)

// parseRanges turns CIDR strings into networks. A malformed entry is skipped,
// so a typo can never widen what the guard blocks.
func parseRanges(cidrs []string) []*net.IPNet {
	blocks := make([]*net.IPNet, 0, len(cidrs))
	for _, cidr := range cidrs {
		_, block, err := net.ParseCIDR(cidr)
		if err != nil {
			continue
		}
		blocks = append(blocks, block)
	}
	return blocks
}

// newGuardedTransport builds the HTTP transport used by default. It never
// picks up a proxy, so the address checks below are not bypassed.
func newGuardedTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           newGuardedDialContext(15 * time.Second),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

// newGuardedDialContext returns a dialer that resolves a host once, checks
// every answer and connects to a checked address literal.
func newGuardedDialContext(timeout time.Duration) func(context.Context, string, string) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	return guardedDialContext(net.DefaultResolver.LookupIPAddr, dialer.DialContext)
}

// guardedDialContext builds the dialer used by the transport.
//
// The host name is resolved up front and the socket layer is handed an
// address literal, so a resolver that answers differently on the second
// lookup cannot swap the destination after the check.
func guardedDialContext(
	lookupIP func(context.Context, string) ([]net.IPAddr, error),
	dial func(context.Context, string, string) (net.Conn, error),
) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fmt.Errorf("mcp address is invalid")
		}
		host = strings.Trim(host, "[]")
		if literal := net.ParseIP(host); literal != nil {
			if !addressAllowed(literal) {
				return nil, fmt.Errorf("mcp address is not allowed")
			}
			return dial(ctx, network, net.JoinHostPort(literal.String(), port))
		}
		answers, err := lookupIP(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("mcp address cannot be resolved: %w", err)
		}
		var lastErr error
		for _, answer := range answers {
			if !addressAllowed(answer.IP) {
				continue
			}
			conn, dialErr := dial(ctx, network, net.JoinHostPort(answer.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
			if ctx.Err() != nil {
				return nil, lastErr
			}
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("mcp address is not allowed")
	}
}

// addressAllowed reports whether a single address may be dialed.
//
// Loopback and private addresses stay reachable because a stored MCP server
// definition often points at a service on the same machine or network.
func addressAllowed(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	for _, block := range reservedBlocks {
		if block.Contains(ip) {
			return false
		}
	}
	return true
}
