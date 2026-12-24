package main

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// checkHost refuses requests addressed to a name this server is not known by.
//
// Without it, a website could point its own domain at this machine (DNS
// rebinding) and read the archive through the visitor's browser, which would
// treat the responses as coming from that website. Such requests always carry
// the website's domain in Host, so IP addresses and localhost are safe to accept.
// Other names must be the listen host or be listed in allowed, comma separated.
func checkHost(next http.Handler, listen, allowed string) http.Handler {
	names := map[string]bool{"localhost": true}

	for _, name := range append(strings.Split(allowed, ","), listen) {
		if name = hostName(name); name != "" {
			names[name] = true
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := hostName(r.Host)

		if _, err := netip.ParseAddr(name); err != nil && !names[name] {
			http.Error(w, "Snaparser does not recognise this host name. Open it by IP address or localhost, or add the name to --allowed-hosts.", http.StatusForbidden)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// hostName reduces a host with an optional port to a comparable name.
func hostName(host string) string {
	host = strings.TrimSpace(host)

	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}

	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")

	return strings.ToLower(strings.TrimSuffix(host, "."))
}
