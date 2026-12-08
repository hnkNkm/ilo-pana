package client

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"ilo-pana/internal/config"
)

// buildTransport returns the HTTP transport for the given options. With the
// zero value it is the shared http.DefaultTransport (certificate checks with
// the system roots, proxy from the environment, HTTP/2, connection reuse
// across clients). Any option produces a dedicated clone of it; release its
// idle connections with Client.Close.
func buildTransport(opts config.TransportOptions) (http.RoundTripper, error) {
	if !needsDedicatedTransport(opts) {
		return http.DefaultTransport, nil
	}

	t := http.DefaultTransport.(*http.Transport).Clone()

	tlsConfig := &tls.Config{}
	if t.TLSClientConfig != nil {
		tlsConfig = t.TLSClientConfig.Clone()
	}
	tlsConfig.InsecureSkipVerify = opts.Insecure //nolint:gosec // explicit user request (-k)

	if opts.CACertFile != "" {
		pem, err := os.ReadFile(opts.CACertFile)
		if err != nil {
			return nil, fmt.Errorf("failed to read CA certificate file: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("no valid PEM certificates found in %s", opts.CACertFile)
		}
		tlsConfig.RootCAs = pool
	}

	if opts.ClientCertFile != "" {
		keyFile := opts.ClientKeyFile
		if keyFile == "" {
			keyFile = opts.ClientCertFile // a combined PEM, like curl accepts
		}
		cert, err := tls.LoadX509KeyPair(opts.ClientCertFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("failed to load client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}

	if opts.HTTP1Only {
		t.ForceAttemptHTTP2 = false
		t.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		tlsConfig.NextProtos = []string{"http/1.1"}
	}
	t.TLSClientConfig = tlsConfig

	if opts.ProxyURL != "" {
		proxy, err := url.Parse(opts.ProxyURL)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy URL: %w", err)
		}
		t.Proxy = http.ProxyURL(proxy)
	}

	if opts.ConnectTimeout > 0 {
		dialer := &net.Dialer{Timeout: opts.ConnectTimeout, KeepAlive: 30 * time.Second}
		t.DialContext = dialer.DialContext
	}
	return t, nil
}

func needsDedicatedTransport(opts config.TransportOptions) bool {
	return opts.Insecure || opts.CACertFile != "" || opts.ClientCertFile != "" ||
		opts.ProxyURL != "" || opts.ConnectTimeout > 0 || opts.HTTP1Only
}

// redirectPolicy returns the CheckRedirect function for the options: the hop
// limit (default 10), no following at all, recording of the followed hops
// and removal of secrets when a hop leaves the host (see sameHost).
func redirectPolicy(opts config.TransportOptions) func(*http.Request, []*http.Request) error {
	limit := opts.MaxRedirects
	if limit <= 0 {
		limit = maxRedirects
	}
	return func(req *http.Request, via []*http.Request) error {
		if opts.NoFollow {
			return http.ErrUseLastResponse
		}
		if rec := recorderFrom(req); rec != nil && req.Response != nil {
			prev := via[len(via)-1]
			rec.addRedirect(Hop{Method: prev.Method, URL: prev.URL.String(), StatusCode: req.Response.StatusCode})
		}
		if len(via) > limit { // via holds every request sent so far, so len(via)-1 redirects were followed before this one
			return fmt.Errorf("stopped after %d redirects", limit)
		}
		if !sameHost(via[0].URL, req.URL) {
			stripSecrets(req.Header)
		}
		return nil
	}
}
