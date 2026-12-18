package clientip

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"

	echo "github.com/theopenlane/echox"
)

const (
	// ForwardedClientIPHeader carries the originating visitor IP asserted by a trusted forwarding proxy
	ForwardedClientIPHeader = "X-Openlane-Client-IP"
	// ForwarderSecretHeader carries the shared secret a trusted forwarding proxy presents
	ForwarderSecretHeader = "X-Openlane-Forwarder-Secret" //nolint:gosec // header name, not a credential

	// HeaderCFConnectingIP is the visitor IP header Cloudflare sets on every proxied request
	HeaderCFConnectingIP = "CF-Connecting-IP"
	// HeaderTrueClientIP is the visitor IP header Cloudflare sets when True-Client-IP is enabled (Enterprise)
	HeaderTrueClientIP = "True-Client-IP"
	// SourceRemoteAddr names the socket peer as an entry in a header precedence list
	SourceRemoteAddr = "RemoteAddr"
)

// DefaultHeaders is the header precedence used to derive the originating client IP
// prefers CF-Connecting-IP, then True-Client-IP, falls back to the RemoteAddr
var DefaultHeaders = []string{HeaderCFConnectingIP, HeaderTrueClientIP, SourceRemoteAddr}

// Options controls how the client IP is resolved
type Options struct {
	// ForwarderSecret is the shared secret trusted forwarders present; empty disables ForwardedClientIPHeader
	ForwarderSecret string
	// Headers is the precedence list consulted after the trusted forwarder header; empty uses DefaultHeaders
	Headers []string
	// ForwardedIndexFromBehind selects which X-Forwarded-For entry is used, counted from the last one
	// a negative index, or one past the first entry, skips the header
	ForwardedIndexFromBehind int
}

// TrustedForwardedIP returns the client IP asserted in ForwardedClientIPHeader when the request has the forwarder secret in ForwarderSecretHeader
// it returns an empty string when no secret is configured, the secret does not match, or the asserted value is not a valid IP
func TrustedForwardedIP(req *http.Request, secret string) string {
	if secret == "" {
		return ""
	}

	presented := req.Header.Get(ForwarderSecretHeader)
	if subtle.ConstantTimeCompare([]byte(presented), []byte(secret)) != 1 {
		return ""
	}

	return validIP(req.Header.Get(ForwardedClientIPHeader))
}

// Resolve returns the originating client IP: the trusted forwarder's asserted IP when its secret matches, otherwise
// the first source in the header precedence list holding a valid IP, otherwise the socket peer
// it returns an empty string only when RemoteAddr is not an IP either
func Resolve(req *http.Request, opts Options) string {
	if ip := TrustedForwardedIP(req, opts.ForwarderSecret); ip != "" {
		return ip
	}

	headers := opts.Headers
	if len(headers) == 0 {
		headers = DefaultHeaders
	}

	for _, source := range headers {
		if ip := sourceIP(req, source, opts); ip != "" {
			return ip
		}
	}

	return remoteIP(req)
}

// Extractor returns an echo IPExtractor backed by Resolve, so c.RealIP() (request logs, audit records)
// resolves the client IP the same way as the rate limiter
func Extractor(opts Options) echo.IPExtractor {
	return func(req *http.Request) string {
		return Resolve(req, opts)
	}
}

// sourceIP returns the IP one entry of the header precedence list yields, or an empty string
func sourceIP(req *http.Request, source string, opts Options) string {
	switch {
	case strings.EqualFold(source, SourceRemoteAddr):
		return remoteIP(req)
	case strings.EqualFold(source, echo.HeaderXForwardedFor):
		return forwardedIP(req, opts.ForwardedIndexFromBehind)
	default:
		return validIP(req.Header.Get(source))
	}
}

// forwardedIP returns the X-Forwarded-For entry indexFromBehind hops before the last, across every header line
// it returns an empty string when there are too few hops or the entry is not an IP
func forwardedIP(req *http.Request, indexFromBehind int) string {
	lines := req.Header.Values(echo.HeaderXForwardedFor)
	if len(lines) == 0 || indexFromBehind < 0 {
		return ""
	}

	hops := strings.Split(strings.Join(lines, ","), ",")

	index := len(hops) - 1 - indexFromBehind
	if index < 0 {
		return ""
	}

	return validIP(hops[index])
}

// remoteIP returns the socket peer's IP, with or without a port on RemoteAddr
func remoteIP(req *http.Request) string {
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		host = req.RemoteAddr
	}

	return validIP(host)
}

// validIP returns value in canonical form when it is an IP, brackets and surrounding space allowed, otherwise an empty string
func validIP(value string) string {
	ip := net.ParseIP(strings.Trim(strings.TrimSpace(value), "[]"))
	if ip == nil {
		return ""
	}

	return ip.String()
}
