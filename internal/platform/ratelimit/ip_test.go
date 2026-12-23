package ratelimit

import (
	"net/http/httptest"
	"testing"
)

func TestIPResolverUsesRemoteAddressByDefault(t *testing.T) {
	resolver, err := NewIPResolver(nil)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "192.0.2.10:12345"
	request.Header.Set("X-Forwarded-For", "198.51.100.99")
	got, ok := resolver(request)
	if !ok || got != "192.0.2.10" {
		t.Fatalf("resolved IP = %q, found=%v", got, ok)
	}
}

func TestIPResolverTrustsForwardedChainOnlyFromTrustedProxy(t *testing.T) {
	resolver, err := NewIPResolver([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "10.0.0.10:443"
	request.Header.Set("X-Forwarded-For", "198.51.100.20, 10.0.0.9")
	got, ok := resolver(request)
	if !ok || got != "198.51.100.20" {
		t.Fatalf("resolved IP = %q, found=%v", got, ok)
	}
}

func TestIPResolverIgnoresSpoofedForwardedHeaderFromUntrustedPeer(t *testing.T) {
	resolver, err := NewIPResolver([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "203.0.113.10:1234"
	request.Header.Set("X-Forwarded-For", "198.51.100.20")
	got, ok := resolver(request)
	if !ok || got != "203.0.113.10" {
		t.Fatalf("resolved IP = %q, found=%v", got, ok)
	}
}

func TestIPResolverFallsBackToPeerForMalformedForwardedChain(t *testing.T) {
	resolver, err := NewIPResolver([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "10.0.0.10:443"
	request.Header.Set("X-Forwarded-For", "not-an-ip")
	got, ok := resolver(request)
	if !ok || got != "10.0.0.10" {
		t.Fatalf("resolved IP = %q, found=%v", got, ok)
	}
}

func TestIPResolverRejectsInvalidTrustedCIDR(t *testing.T) {
	for _, cidr := range []string{"not-a-cidr", "0.0.0.0/0", "::/0"} {
		if _, err := NewIPResolver([]string{cidr}); err == nil {
			t.Fatalf("expected invalid CIDR error for %q", cidr)
		}
	}
}
