package client

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/config"
)

func tlsServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func okHandler(w http.ResponseWriter, r *http.Request) { w.Write([]byte("secure")) }

func writeCertPEM(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ca.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newOptsClient(t *testing.T, url string, opts config.TransportOptions) *Client {
	t.Helper()
	c := newDoClient(t, &config.Config{URL: url, Transport: opts})
	t.Cleanup(c.Close)
	return c
}

func TestTLS_UntrustedCertificateFailsByDefault(t *testing.T) {
	srv := tlsServer(t, okHandler)
	c := newOptsClient(t, srv.URL, config.TransportOptions{})
	_, err := c.Do(context.Background())
	if err == nil || ExitCode(err) != ExitConnection {
		t.Fatalf("Do() error = %v, exit %d; want a certificate error (exit 3)", err, ExitCode(err))
	}
}

func TestTLS_InsecureSkipsVerification(t *testing.T) {
	srv := tlsServer(t, okHandler)
	c := newOptsClient(t, srv.URL, config.TransportOptions{Insecure: true})
	res, err := c.Do(context.Background())
	if err != nil || string(res.Body) != "secure" {
		t.Fatalf("Do() = %v, %v", res, err)
	}
}

func TestTLS_CACertFile(t *testing.T) {
	srv := tlsServer(t, okHandler)

	c := newOptsClient(t, srv.URL, config.TransportOptions{CACertFile: writeCertPEM(t, srv)})
	res, err := c.Do(context.Background())
	if err != nil || string(res.Body) != "secure" {
		t.Fatalf("trusting the server's certificate: %v, %v", res, err)
	}

	// A CA that did not sign the server certificate is rejected. (All
	// httptest servers share one certificate, so use an unrelated one.)
	unrelated, _ := writeClientCert(t)
	c = newOptsClient(t, srv.URL, config.TransportOptions{CACertFile: unrelated})
	if _, err := c.Do(context.Background()); ExitCode(err) != ExitConnection {
		t.Errorf("wrong CA: error = %v, want certificate failure", err)
	}
}

func TestTLS_BadCertificateFilesAreErrors(t *testing.T) {
	dir := t.TempDir()
	notPEM := filepath.Join(dir, "junk.pem")
	if err := os.WriteFile(notPEM, []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, opts := range map[string]config.TransportOptions{
		"missing CA":    {CACertFile: filepath.Join(dir, "nope.pem")},
		"junk CA":       {CACertFile: notPEM},
		"missing cert":  {ClientCertFile: filepath.Join(dir, "nope.pem")},
		"junk cert/key": {ClientCertFile: notPEM, ClientKeyFile: notPEM},
	} {
		if _, err := New(&config.Config{URL: "https://x.test", Transport: opts}); err == nil {
			t.Errorf("%s: New() should fail", name)
		}
	}
}

// writeClientCert creates a self-signed client certificate and key.
func writeClientCert(t *testing.T) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "ilo-pana-test-client"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "client.pem"), filepath.Join(dir, "client.key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile
}

func TestTLS_ClientCertificate(t *testing.T) {
	var subject string
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.PeerCertificates) > 0 {
			subject = r.TLS.PeerCertificates[0].Subject.CommonName
		}
		w.Write([]byte("mtls"))
	}))
	srv.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert}
	srv.StartTLS()
	defer srv.Close()
	certFile, keyFile := writeClientCert(t)

	c := newOptsClient(t, srv.URL, config.TransportOptions{Insecure: true, ClientCertFile: certFile, ClientKeyFile: keyFile})
	res, err := c.Do(context.Background())
	if err != nil || string(res.Body) != "mtls" || subject != "ilo-pana-test-client" {
		t.Fatalf("Do() = %v, %v; server saw client %q", res, err, subject)
	}

	// Without a client certificate the handshake is refused.
	c = newOptsClient(t, srv.URL, config.TransportOptions{Insecure: true})
	if _, err := c.Do(context.Background()); err == nil {
		t.Error("expected the server to reject a client without certificate")
	}
}

func TestHTTP1Only(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(okHandler))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	c := newOptsClient(t, srv.URL, config.TransportOptions{Insecure: true})
	res, err := c.Do(context.Background())
	if err != nil || res.Proto != "HTTP/2.0" {
		t.Fatalf("default: proto %v, err %v; want HTTP/2.0", res, err)
	}

	c = newOptsClient(t, srv.URL, config.TransportOptions{Insecure: true, HTTP1Only: true})
	res, err = c.Do(context.Background())
	if err != nil || res.Proto != "HTTP/1.1" {
		t.Fatalf("--http1.1: proto %v, err %v; want HTTP/1.1", res, err)
	}
}

func TestProxy_ExplicitProxyIsUsed(t *testing.T) {
	var proxied string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied = r.Method + " " + r.URL.String()
		w.Write([]byte("via proxy"))
	}))
	defer proxy.Close()

	// The target does not exist: only the proxy can answer.
	c := newOptsClient(t, "http://target.invalid/path?q=1", config.TransportOptions{ProxyURL: proxy.URL})
	res, err := c.Do(context.Background())
	if err != nil || string(res.Body) != "via proxy" {
		t.Fatalf("Do() = %v, %v", res, err)
	}
	if proxied != "GET http://target.invalid/path?q=1" {
		t.Errorf("proxy saw %q", proxied)
	}
}

func TestProxy_DefaultKeepsEnvironmentProxy(t *testing.T) {
	rt, err := buildTransport(config.TransportOptions{})
	if err != nil || rt != http.DefaultTransport {
		t.Fatalf("zero options should share http.DefaultTransport, got %v, %v", rt, err)
	}
	if http.DefaultTransport.(*http.Transport).Proxy == nil {
		t.Error("DefaultTransport lost its environment proxy")
	}

	// Other options keep the environment proxy unless --proxy is given.
	rt, err = buildTransport(config.TransportOptions{Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	tr := rt.(*http.Transport)
	if tr == http.DefaultTransport || tr.Proxy == nil {
		t.Errorf("dedicated transport should be a clone that still has the environment proxy (proxy set: %v)", tr.Proxy != nil)
	}
	rt, _ = buildTransport(config.TransportOptions{ProxyURL: "http://proxy.test:3128"})
	req, _ := http.NewRequest("GET", "http://example.com", nil)
	if u, err := rt.(*http.Transport).Proxy(req); err != nil || u.String() != "http://proxy.test:3128" {
		t.Errorf("explicit proxy = %v, %v", u, err)
	}
}

func redirectChainServer(t *testing.T, hops int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := 0
		if rest, ok := strings.CutPrefix(r.URL.Path, "/hop/"); ok {
			for _, ch := range rest {
				n = n*10 + int(ch-'0')
			}
		}
		if n < hops {
			http.Redirect(w, r, "/hop/"+string(rune('0'+n+1)), http.StatusFound)
			return
		}
		w.Write([]byte("arrived"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRedirects_MaxRedirsLimit(t *testing.T) {
	srv := redirectChainServer(t, 3)

	c := newOptsClient(t, srv.URL+"/hop/0", config.TransportOptions{MaxRedirects: 2})
	if _, err := c.Do(context.Background()); err == nil || !strings.Contains(err.Error(), "stopped after 2 redirects") {
		t.Errorf("limit 2 with a 3-hop chain: error = %v", err)
	}

	c = newOptsClient(t, srv.URL+"/hop/0", config.TransportOptions{MaxRedirects: 3})
	res, err := c.Do(context.Background())
	if err != nil || string(res.Body) != "arrived" || len(res.Redirects) != 3 {
		t.Errorf("limit 3: %v, %v", res, err)
	}

	// The default follows up to 10 redirects.
	long := redirectChainServer(t, 9)
	c = newOptsClient(t, long.URL+"/hop/0", config.TransportOptions{})
	if res, err := c.Do(context.Background()); err != nil || len(res.Redirects) != 9 {
		t.Errorf("default limit: %v, %v", res, err)
	}
}

func TestRedirects_NoFollowReturnsTheRedirectResponse(t *testing.T) {
	srv := redirectChainServer(t, 3)
	c := newOptsClient(t, srv.URL+"/hop/0", config.TransportOptions{NoFollow: true})
	res, err := c.Do(context.Background())
	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	if res.StatusCode != 302 || len(res.Redirects) != 0 || len(res.HeaderValues("Location")) != 1 {
		t.Errorf("status %d, hops %v, Location %v; want the 302 itself", res.StatusCode, res.Redirects, res.HeaderValues("Location"))
	}
	if res.URL != srv.URL+"/hop/0" {
		t.Errorf("URL = %q", res.URL)
	}
}

func TestConnectTimeoutAppliesToTheDial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(okHandler))
	defer srv.Close()

	// An impossibly short limit must fail the dial with a timeout.
	c := newOptsClient(t, srv.URL, config.TransportOptions{ConnectTimeout: time.Nanosecond})
	_, err := c.Do(context.Background())
	if ExitCode(err) != ExitTimeout {
		t.Errorf("error = %v, exit %d; want timeout (4)", err, ExitCode(err))
	}

	// A sensible limit does not get in the way.
	c = newOptsClient(t, srv.URL, config.TransportOptions{ConnectTimeout: 5 * time.Second})
	if res, err := c.Do(context.Background()); err != nil || string(res.Body) != "secure" {
		t.Errorf("Do() = %v, %v", res, err)
	}
}

func TestProxyURLParsesForUnusualButValidValues(t *testing.T) {
	u, _ := url.Parse("socks5://127.0.0.1:1080")
	if _, err := buildTransport(config.TransportOptions{ProxyURL: u.String()}); err != nil {
		t.Errorf("socks5 proxy: %v", err)
	}
}
