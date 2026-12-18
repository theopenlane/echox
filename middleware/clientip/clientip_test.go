package clientip_test

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	echo "github.com/theopenlane/echox"
	"github.com/theopenlane/echox/middleware/clientip"
)

func TestExtractor(t *testing.T) {
	t.Parallel()

	const secret = "forwarder-secret"

	tests := []struct {
		name       string
		opts       clientip.Options
		headers    map[string]string
		remoteAddr string
		expected   string
	}{
		{
			name: "trusted forwarder ip wins over cloudflare",
			opts: clientip.Options{ForwarderSecret: secret},
			headers: map[string]string{
				clientip.ForwarderSecretHeader:   secret,
				clientip.ForwardedClientIPHeader: "203.0.113.7",
				clientip.HeaderCFConnectingIP:    "198.51.100.1",
			},
			expected: "203.0.113.7",
		},
		{
			name: "wrong secret falls back to cloudflare",
			opts: clientip.Options{ForwarderSecret: secret},
			headers: map[string]string{
				clientip.ForwarderSecretHeader:   "nope",
				clientip.ForwardedClientIPHeader: "203.0.113.7",
				clientip.HeaderCFConnectingIP:    "198.51.100.1",
			},
			expected: "198.51.100.1",
		},
		{
			name: "no configured secret ignores the forwarded header",
			opts: clientip.Options{},
			headers: map[string]string{
				clientip.ForwarderSecretHeader:   "",
				clientip.ForwardedClientIPHeader: "203.0.113.7",
				clientip.HeaderCFConnectingIP:    "198.51.100.1",
			},
			expected: "198.51.100.1",
		},
		{
			name: "invalid forwarded ip falls back",
			opts: clientip.Options{ForwarderSecret: secret},
			headers: map[string]string{
				clientip.ForwarderSecretHeader:   secret,
				clientip.ForwardedClientIPHeader: "not-an-ip",
				clientip.HeaderCFConnectingIP:    "198.51.100.1",
			},
			expected: "198.51.100.1",
		},
		{
			name: "client supplied x-forwarded-for is ignored by default",
			opts: clientip.Options{},
			headers: map[string]string{
				echo.HeaderXForwardedFor: "6.6.6.6, 198.51.100.1",
			},
			expected: "192.0.2.1",
		},
		{
			name: "true-client-ip used when cloudflare header absent",
			opts: clientip.Options{},
			headers: map[string]string{
				clientip.HeaderTrueClientIP: "198.51.100.9",
			},
			expected: "198.51.100.9",
		},
		{
			name: "configured x-forwarded-for counts from the end",
			opts: clientip.Options{Headers: []string{"X-Forwarded-For"}, ForwardedIndexFromBehind: 1},
			headers: map[string]string{
				echo.HeaderXForwardedFor: "6.6.6.6, 198.51.100.1, 10.0.0.1",
			},
			expected: "198.51.100.1",
		},
		{
			name:     "no headers uses the socket peer",
			opts:     clientip.Options{ForwarderSecret: secret},
			headers:  map[string]string{},
			expected: "192.0.2.1",
		},
		{
			name:     "configured headers without remoteaddr still fall back to the socket peer",
			opts:     clientip.Options{Headers: []string{clientip.HeaderCFConnectingIP}},
			headers:  map[string]string{},
			expected: "192.0.2.1",
		},
		{
			name: "secret configured but not presented falls back to cloudflare",
			opts: clientip.Options{ForwarderSecret: secret},
			headers: map[string]string{
				clientip.ForwardedClientIPHeader: "203.0.113.7",
				clientip.HeaderCFConnectingIP:    "198.51.100.1",
			},
			expected: "198.51.100.1",
		},
		{
			name: "bracketed ipv6 from the trusted forwarder is accepted",
			opts: clientip.Options{ForwarderSecret: secret},
			headers: map[string]string{
				clientip.ForwarderSecretHeader:   secret,
				clientip.ForwardedClientIPHeader: " [2001:db8::7] ",
			},
			expected: "2001:db8::7",
		},
		{
			name: "invalid cloudflare ip falls through to the next source",
			opts: clientip.Options{},
			headers: map[string]string{
				clientip.HeaderCFConnectingIP: "not-an-ip",
				clientip.HeaderTrueClientIP:   "198.51.100.9",
			},
			expected: "198.51.100.9",
		},
		{
			name: "invalid cloudflare ip with no other header uses the socket peer",
			opts: clientip.Options{},
			headers: map[string]string{
				clientip.HeaderCFConnectingIP: "random-per-request",
			},
			expected: "192.0.2.1",
		},
		{
			name: "cloudflare ipv6 is canonicalized",
			opts: clientip.Options{},
			headers: map[string]string{
				clientip.HeaderCFConnectingIP: "2001:DB8:0:0::1",
			},
			expected: "2001:db8::1",
		},
		{
			name: "negative forwarded index skips the header",
			opts: clientip.Options{Headers: []string{echo.HeaderXForwardedFor}, ForwardedIndexFromBehind: -1},
			headers: map[string]string{
				echo.HeaderXForwardedFor: "6.6.6.6",
			},
			expected: "192.0.2.1",
		},
		{
			name: "forwarded index past the first hop skips the header",
			opts: clientip.Options{Headers: []string{echo.HeaderXForwardedFor}, ForwardedIndexFromBehind: 1},
			headers: map[string]string{
				echo.HeaderXForwardedFor: "6.6.6.6",
			},
			expected: "192.0.2.1",
		},
		{
			name: "invalid forwarded hop skips the header",
			opts: clientip.Options{Headers: []string{echo.HeaderXForwardedFor}},
			headers: map[string]string{
				echo.HeaderXForwardedFor: "198.51.100.1, garbage",
			},
			expected: "192.0.2.1",
		},
		{
			name: "remoteaddr source matches case insensitively",
			opts: clientip.Options{Headers: []string{"remoteaddr"}},
			headers: map[string]string{
				clientip.HeaderCFConnectingIP: "198.51.100.1",
			},
			expected: "192.0.2.1",
		},
		{
			name:       "ipv6 socket peer",
			opts:       clientip.Options{},
			remoteAddr: "[2001:db8::1]:443",
			expected:   "2001:db8::1",
		},
		{
			name:       "socket peer without a port",
			opts:       clientip.Options{},
			remoteAddr: "192.0.2.5",
			expected:   "192.0.2.5",
		},
		{
			name:       "socket peer that is not an ip",
			opts:       clientip.Options{},
			remoteAddr: "not-an-addr",
			expected:   "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest("GET", "/", nil)

			req.RemoteAddr = "192.0.2.1:1234"
			if tc.remoteAddr != "" {
				req.RemoteAddr = tc.remoteAddr
			}

			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}

			assert.Equal(t, tc.expected, clientip.Extractor(tc.opts)(req))
		})
	}
}

func TestResolveReadsEveryForwardedForLine(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	req.Header.Add(echo.HeaderXForwardedFor, "6.6.6.6")
	req.Header.Add(echo.HeaderXForwardedFor, "198.51.100.1, 10.0.0.1")

	opts := clientip.Options{Headers: []string{echo.HeaderXForwardedFor}, ForwardedIndexFromBehind: 1}

	assert.Equal(t, "198.51.100.1", clientip.Resolve(req, opts))
}

func TestResolveFallsBackToSocketPeer(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.0.2.1:1234"

	opts := clientip.Options{Headers: []string{clientip.HeaderCFConnectingIP}}

	assert.Equal(t, "192.0.2.1", clientip.Resolve(req, opts))
	assert.Equal(t, clientip.Resolve(req, opts), clientip.Extractor(opts)(req))
}
