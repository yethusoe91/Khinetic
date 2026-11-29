package main

import (
	"net"
	"strings"
)

func hostOnly(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return strings.Trim(hostport, "[]")
}

func localName(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func browserURL(cfg config) string {
	host := cfg.host
	if host == "" {
		host = defaultHost
	}
	_, port, err := net.SplitHostPort(cfg.addr)
	if err != nil || port == "" {
		return "http://" + cfg.addr
	}
	if port == "80" {
		return "http://" + host
	}
	return "http://" + net.JoinHostPort(host, port)
}
