package config

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

var hostLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func (c *Config) validateNetwork() error {
	c.Listen = strings.TrimSpace(c.Listen)
	if strings.EqualFold(c.Listen, "localhost") {
		c.Listen = "127.0.0.1"
	}
	ip, err := netip.ParseAddr(c.Listen)
	if err != nil {
		return errors.New("listen must be an IP address, use --port for the port number")
	}
	c.Listen = ip.Unmap().String()
	for i, entry := range c.AllowedHosts {
		name := strings.TrimSuffix(strings.TrimSpace(entry), ".")
		if ip, err := netip.ParseAddr(name); err == nil {
			c.AllowedHosts[i] = ip.Unmap().String()
			continue
		}
		for _, label := range strings.Split(name, ".") {
			if len(name) > 253 || !hostLabel.MatchString(label) {
				return errors.New("allowedHosts entries must be hostnames or IP addresses without a scheme, port or path")
			}
		}
		c.AllowedHosts[i] = name
	}
	return nil
}

func (c Config) ListenHTTP(port int) (net.Listener, error) {
	// Keep 0.0.0.0 IPv4-only even on hosts with dual-stack sockets.
	network := "tcp4"
	if strings.Contains(c.Listen, ":") {
		network = "tcp6"
	}
	return net.Listen(network, net.JoinHostPort(c.Listen, strconv.Itoa(port)))
}

// Accept the actual destination IP even on a wildcard listener. Additional
// hostnames are explicit so a hostname resolving to the LAN cannot rebind to it.
func (c Settings) AcceptHost(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			host = host[1 : len(host)-1]
		}
	}
	host = strings.TrimSuffix(host, ".")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if ip.IsLoopback() {
			return true
		}
		if addr, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && ip == addr.AddrPort().Addr().Unmap() {
			return true
		}
		host = ip.String()
	}
	for _, name := range c.AllowedHosts {
		if strings.EqualFold(host, name) {
			return true
		}
	}
	return false
}
