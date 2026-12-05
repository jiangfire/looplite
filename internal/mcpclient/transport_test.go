package mcpclient

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
)

// recordingDialer collects the addresses the guard hands to the socket layer
// and never touches the network.
func recordingDialer(dialed *[]string) func(context.Context, string, string) (net.Conn, error) {
	return func(_ context.Context, network, address string) (net.Conn, error) {
		*dialed = append(*dialed, network+" "+address)
		return nil, nil
	}
}

// fixedResolver answers every lookup with the same addresses.
func fixedResolver(host string, answers []string) func(context.Context, string) ([]net.IPAddr, error) {
	return func(_ context.Context, asked string) ([]net.IPAddr, error) {
		if asked != host {
			return nil, errors.New("unexpected lookup for " + asked)
		}
		resolved := make([]net.IPAddr, 0, len(answers))
		for _, answer := range answers {
			ip := net.ParseIP(answer)
			if ip == nil {
				return nil, errors.New("bad test answer " + answer)
			}
			resolved = append(resolved, net.IPAddr{IP: ip})
		}
		return resolved, nil
	}
}

// The host name is resolved once and the checked address is dialled, so a
// resolver that answers differently later cannot move the destination.
func TestGuardDialsTheAddressItChecked(t *testing.T) {
	var dialed []string
	dial := guardedDialContext(fixedResolver("docs.example.com", []string{"93.184.216.34"}), recordingDialer(&dialed))
	if _, err := dial(context.Background(), "tcp", "docs.example.com:8443"); err != nil {
		t.Fatalf("dial: %v", err)
	}
	if len(dialed) != 1 || dialed[0] != "tcp 93.184.216.34:8443" {
		t.Fatalf("dialed %v, want the resolved address", dialed)
	}
}

// A refused answer is skipped in favour of an allowed one, and the dial
// target stays an address literal.
func TestGuardSkipsARefusedAnswer(t *testing.T) {
	var dialed []string
	dial := guardedDialContext(
		fixedResolver("mixed.example.com", []string{"169.254.169.254", "100.64.0.1", "93.184.216.34"}),
		recordingDialer(&dialed),
	)
	if _, err := dial(context.Background(), "tcp", "mixed.example.com:80"); err != nil {
		t.Fatalf("dial: %v", err)
	}
	if len(dialed) != 1 || dialed[0] != "tcp 93.184.216.34:80" {
		t.Fatalf("dialed %v, want only the allowed address", dialed)
	}
}

func TestGuardRefusesSpecialPurposeAddresses(t *testing.T) {
	refused := []string{
		"169.254.169.254",
		"fe80::1",
		"ff02::1",
		"100.64.0.1",
		"100.100.100.200",
		"198.18.0.1",
		"64:ff9b::a00:1",
		"0.1.2.3",
		"0.0.0.0",
		"::",
	}
	for _, address := range refused {
		t.Run("literal "+address, func(t *testing.T) {
			var dialed []string
			dial := guardedDialContext(fixedResolver("unused.example.com", nil), recordingDialer(&dialed))
			_, err := dial(context.Background(), "tcp", net.JoinHostPort(address, "443"))
			if err == nil || !strings.Contains(err.Error(), "not allowed") {
				t.Fatalf("the literal %s was accepted: %v", address, err)
			}
			if len(dialed) != 0 {
				t.Fatalf("the literal %s was dialled: %v", address, dialed)
			}
		})
		t.Run("resolved "+address, func(t *testing.T) {
			var dialed []string
			dial := guardedDialContext(fixedResolver("rebind.example.com", []string{address}), recordingDialer(&dialed))
			_, err := dial(context.Background(), "tcp", "rebind.example.com:443")
			if err == nil || !strings.Contains(err.Error(), "not allowed") {
				t.Fatalf("the resolved %s was accepted: %v", address, err)
			}
			if len(dialed) != 0 {
				t.Fatalf("the resolved %s was dialled: %v", address, dialed)
			}
		})
	}
}

func TestGuardAllowsLoopbackPrivateAndPublicAddresses(t *testing.T) {
	allowed := []string{
		"127.0.0.1",
		"::1",
		"10.1.2.3",
		"172.16.5.4",
		"192.168.1.1",
		"fd00::1",
		"8.8.8.8",
		"93.184.216.34",
		"2606:4700:4700::1111",
	}
	for _, address := range allowed {
		var dialed []string
		dial := guardedDialContext(fixedResolver("unused.example.com", nil), recordingDialer(&dialed))
		if _, err := dial(context.Background(), "tcp", net.JoinHostPort(address, "443")); err != nil {
			t.Fatalf("the address %s was refused: %v", address, err)
		}
		if len(dialed) != 1 {
			t.Fatalf("the address %s produced %v", address, dialed)
		}
	}
}

func TestGuardRejectsUnresolvableAndMalformedAddresses(t *testing.T) {
	var dialed []string
	dial := guardedDialContext(func(context.Context, string) ([]net.IPAddr, error) {
		return nil, errors.New("dns down")
	}, recordingDialer(&dialed))
	if _, err := dial(context.Background(), "tcp", "gone.example.com:443"); err == nil || !strings.Contains(err.Error(), "cannot be resolved") {
		t.Fatalf("an unresolvable host was accepted: %v", err)
	}
	if _, err := dial(context.Background(), "tcp", "missing-port"); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("a malformed address was accepted: %v", err)
	}
	if len(dialed) != 0 {
		t.Fatalf("dialed %v", dialed)
	}
}

// The production transport dials directly and never picks up a proxy.
func TestTransportDialsDirectlyWithoutAProxy(t *testing.T) {
	transport := newGuardedTransport()
	if transport.Proxy != nil || transport.DialContext == nil {
		t.Fatal("the transport must dial directly without a proxy")
	}
	if _, err := transport.DialContext(context.Background(), "tcp", "169.254.169.254:80"); err == nil {
		t.Fatal("the transport accepted a metadata address")
	}
}

func TestGuardFallsBackToTheNextAllowedAddress(t *testing.T) {
	var dialed []string
	dial := guardedDialContext(
		fixedResolver("dual.example.com", []string{"fd00::1", "169.254.169.254", "93.184.216.34"}),
		func(_ context.Context, network, address string) (net.Conn, error) {
			dialed = append(dialed, network+" "+address)
			if address == "[fd00::1]:443" {
				return nil, errors.New("network is unreachable")
			}
			return nil, nil
		},
	)
	if _, err := dial(context.Background(), "tcp", "dual.example.com:443"); err != nil {
		t.Fatalf("the dial did not fall back: %v", err)
	}
	if len(dialed) != 2 || dialed[0] != "tcp [fd00::1]:443" || dialed[1] != "tcp 93.184.216.34:443" {
		t.Fatalf("dialed %v, want the refused address to be skipped", dialed)
	}
}

func TestGuardReportsTheDialErrorWhenEveryAllowedAddressFails(t *testing.T) {
	var dialed []string
	dial := guardedDialContext(
		fixedResolver("down.example.com", []string{"169.254.169.254", "93.184.216.34"}),
		func(_ context.Context, network, address string) (net.Conn, error) {
			dialed = append(dialed, network+" "+address)
			return nil, errors.New("connection refused")
		},
	)
	_, err := dial(context.Background(), "tcp", "down.example.com:443")
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("error = %v, want the dial failure", err)
	}
	if len(dialed) != 1 || dialed[0] != "tcp 93.184.216.34:443" {
		t.Fatalf("dialed %v", dialed)
	}
}

func TestReservedRangesAreParsed(t *testing.T) {
	if len(reservedBlocks) != len(reservedRanges) {
		t.Fatalf("parsed %d reserved ranges, want %d", len(reservedBlocks), len(reservedRanges))
	}
}
