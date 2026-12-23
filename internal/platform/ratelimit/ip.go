package ratelimit

import (
	"errors"
	"net"
	"net/http"
	"strings"
)

type IPResolver func(*http.Request) (string, bool)

// NewIPResolver trusts X-Forwarded-For only when the immediate peer is inside
// an explicitly configured trusted CIDR. With no trusted proxies, only
// RemoteAddr is used. Malformed forwarding chains safely fall back to peer IP.
func NewIPResolver(trustedCIDRs []string) (IPResolver, error) {
	trusted := make([]*net.IPNet, 0, len(trustedCIDRs))
	for _, cidr := range trustedCIDRs {
		_, network, err := net.ParseCIDR(strings.TrimSpace(cidr))
		if err != nil {
			return nil, err
		}
		prefix, _ := network.Mask.Size()
		if prefix == 0 {
			return nil, errors.New("rate limit trusted proxy CIDR cannot be a universal route")
		}
		trusted = append(trusted, network)
	}
	return func(r *http.Request) (string, bool) {
		if r == nil {
			return "", false
		}
		peer := parseRemoteIP(r.RemoteAddr)
		if peer == nil {
			return "", false
		}
		if !isTrusted(peer, trusted) {
			return peer.String(), true
		}
		forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
		if forwarded == "" || len(forwarded) > 1024 {
			return peer.String(), true
		}
		parts := strings.Split(forwarded, ",")
		if len(parts) > 16 {
			return peer.String(), true
		}
		chain := make([]net.IP, 0, len(parts))
		for _, part := range parts {
			ip := net.ParseIP(strings.TrimSpace(part))
			if ip == nil {
				return peer.String(), true
			}
			chain = append(chain, ip)
		}
		current := peer
		for index := len(chain) - 1; index >= 0; index-- {
			if !isTrusted(current, trusted) {
				return current.String(), true
			}
			current = chain[index]
		}
		return current.String(), true
	}, nil
}

func parseRemoteIP(remote string) net.IP {
	host, _, err := net.SplitHostPort(remote)
	if err == nil {
		return net.ParseIP(host)
	}
	return net.ParseIP(remote)
}

func remoteIP(remote string) (string, bool) {
	ip := parseRemoteIP(remote)
	if ip == nil {
		return "", false
	}
	return ip.String(), true
}

func isTrusted(ip net.IP, trusted []*net.IPNet) bool {
	for _, network := range trusted {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
