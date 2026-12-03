// Package surfaceguard rejects outbound requests outside the API surface of
// the product an MCP server exposes.
package surfaceguard

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// Mode controls how a violation is handled.
type Mode int

const (
	// ModeOff disables the guard entirely.
	ModeOff Mode = iota
	// ModeShadow logs violations but lets the request through.
	ModeShadow
	// ModeEnforce rejects requests that fall outside the product surface.
	ModeEnforce
)

// String returns the configuration name for the mode.
func (m Mode) String() string {
	switch m {
	case ModeEnforce:
		return "enforce"
	case ModeShadow:
		return "shadow"
	case ModeOff:
		return "off"
	default:
		return fmt.Sprintf("mode(%d)", int(m))
	}
}

// ParseMode parses PRODUCT_SURFACE_GUARD. An empty value means enforce.
func ParseMode(raw string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "enforce", "true":
		return ModeEnforce, nil
	case "shadow":
		return ModeShadow, nil
	case "off", "false":
		return ModeOff, nil
	default:
		return ModeOff, fmt.Errorf("invalid product surface guard mode %q (want enforce, shadow, or off)", raw)
	}
}

// Rule allows a path prefix, optionally on a specific host. An empty Host
// means the host of the configured DigitalOcean API endpoint.
type Rule struct {
	Host   string
	Prefix string
}

// Surface is an http.RoundTripper wrapper that only lets requests through to
// hosts and paths covered by its rules.
type Surface struct {
	apiScheme string
	apiHost   string
	rules     []Rule
	mode      Mode
	logger    *slog.Logger
}

// New builds a Surface for apiEndpoint. A nil logger uses slog.Default().
func New(apiEndpoint string, rules []Rule, mode Mode, logger *slog.Logger) *Surface {
	if logger == nil {
		logger = slog.Default()
	}
	scheme, host := endpointParts(apiEndpoint)
	return &Surface{
		apiScheme: scheme,
		apiHost:   host,
		rules:     rules,
		mode:      mode,
		logger:    logger,
	}
}

// NoRedirect stops the client from following redirects. Redirect targets are
// never revalidated by the request builder.
func NoRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// Transport wraps base with the surface check. A nil Surface or ModeOff
// returns base unchanged. An empty rule set blocks every request.
func (s *Surface) Transport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	if s == nil || s.mode == ModeOff {
		return base
	}
	return &transport{base: base, surface: s}
}

type transport struct {
	base    http.RoundTripper
	surface *Surface
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.surface.check(req.URL); err != nil {
		if t.surface.mode == ModeShadow {
			t.surface.logger.Warn("outbound request outside product surface (shadow)",
				"method", req.Method, "host", req.URL.Host, "path", req.URL.Path, "error", err)
			return t.base.RoundTrip(req)
		}
		return nil, err
	}
	return t.base.RoundTrip(req)
}

func (s *Surface) check(u *url.URL) error {
	if u == nil {
		return errors.New("request has no URL")
	}
	p := cleanPath(u.Path)
	for _, r := range s.rules {
		ruleHost := r.Host
		if ruleHost == "" {
			ruleHost = s.apiHost
		}
		if strings.EqualFold(u.Scheme, s.apiScheme) && sameHost(ruleHost, u) && hasPrefix(p, r.Prefix) {
			return nil
		}
	}
	return fmt.Errorf("request to %s%s is outside this server's product surface", u.Host, u.Path)
}

func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

func hasPrefix(p, prefix string) bool {
	prefix = cleanPath(prefix)
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

func sameHost(ruleHost string, u *url.URL) bool {
	if ruleHost == "" {
		return false
	}
	if host, port, err := net.SplitHostPort(ruleHost); err == nil {
		uHost, uPort, uErr := net.SplitHostPort(u.Host)
		return uErr == nil && strings.EqualFold(host, uHost) && port == uPort
	}
	if !strings.EqualFold(strings.Trim(ruleHost, "[]"), u.Hostname()) {
		return false
	}
	port := u.Port()
	return port == "" || port == defaultPort(u.Scheme)
}

func defaultPort(scheme string) string {
	switch strings.ToLower(scheme) {
	case "https":
		return "443"
	case "http":
		return "80"
	default:
		return ""
	}
}

func endpointParts(raw string) (scheme, host string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "https", ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "https", ""
	}
	if u.Scheme == "" {
		u.Scheme = "https"
	}
	return strings.ToLower(u.Scheme), u.Host
}
