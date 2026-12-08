// Package client handles HTTP client creation and request execution
package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"

	"ilo-pana/internal/config"
	"ilo-pana/internal/request"
	"ilo-pana/internal/response"
	"ilo-pana/internal/sensitive"
	"ilo-pana/internal/session"
)

// maxRedirects is the redirect hop limit (the same as net/http's default).
const maxRedirects = 10

// Client wraps HTTP client functionality
type Client struct {
	httpClient *http.Client
	config     *config.Config
	session    *session.Manager

	// MaxBodyBytes limits how much of a response body Do keeps; 0 means no
	// limit. ExecuteForGUI always applies response.MaxResponseSize.
	MaxBodyBytes int64
}

// New creates a new HTTP client with the specified configuration
func New(cfg *config.Config) (*Client, error) {
	client := &Client{
		httpClient: &http.Client{
			Timeout:       cfg.Timeout,
			CheckRedirect: checkRedirect,
		},
		config: cfg,
	}

	// Initialize session if specified
	if cfg.SessionName != "" {
		opts := &session.Options{
			Dir:   cfg.SessionDir,
			Reset: cfg.SessionNew,
		}

		mgr, err := session.NewManager(cfg.SessionName, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to initialize session: %w", err)
		}

		client.session = mgr
		// Set cookie jar in HTTP client
		client.httpClient.Jar = mgr.GetCookieJar()
	}

	return client, nil
}

// checkRedirect enforces the 10-hop limit and, when a hop leaves the host
// the request started on, drops secret-bearing headers. net/http itself only
// strips Authorization, WWW-Authenticate and Cookie on a host change, so
// custom credentials such as X-Api-Key would otherwise be forwarded to the
// redirect target.
//
// Headers are compared against the initial request: net/http rebuilds each
// hop's headers from it, so a chain A -> B -> C is judged against A.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if rec := recorderFrom(req); rec != nil && req.Response != nil {
		prev := via[len(via)-1]
		rec.addRedirect(Hop{Method: prev.Method, URL: prev.URL.String(), StatusCode: req.Response.StatusCode})
	}
	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}
	if !sameHost(via[0].URL, req.URL) {
		for name := range req.Header {
			if sensitive.ShouldStripOnRedirect(name) {
				req.Header.Del(name)
			}
		}
	}
	return nil
}

// sameHost reports whether two URLs point at the same hostname and port.
// An http -> https upgrade of the same hostname on the default ports counts
// as the same host (it is the ubiquitous "force HTTPS" redirect).
func sameHost(from, to *url.URL) bool {
	if from.Hostname() != to.Hostname() {
		return false
	}
	if from.Scheme == "http" && to.Scheme == "https" && from.Port() == "" && to.Port() == "" {
		return true
	}
	return effectivePort(from) == effectivePort(to)
}

func effectivePort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// prepareRequest builds the HTTP request and applies session headers.
func (c *Client) prepareRequest(ctx context.Context) (*http.Request, error) {
	req, err := request.Build(c.config)
	if err != nil {
		return nil, fmt.Errorf("failed to build request: %w", err)
	}
	req = req.WithContext(ctx)
	if c.session != nil {
		c.session.ApplyToRequest(req)
		if c.config.SessionHeaders {
			for key, value := range c.config.Headers {
				c.session.SetHeader(key, value)
			}
		}
	}
	return req, nil
}

// Execute performs the HTTP request and handles the response
func (c *Client) Execute() error {
	return c.ExecuteContext(context.Background())
}

// ExecuteContext runs the request through Do and prints the outcome for the
// CLI. Cancelling ctx aborts the request, including a response body that is
// still being read.
func (c *Client) ExecuteContext(ctx context.Context) error {
	result, err := c.Do(ctx)
	if result != nil {
		printResult(os.Stdout, result, printOptions{Verbose: c.config.Verbose, Timing: c.config.Timing}, err == nil)
	}
	if err != nil {
		return err
	}

	if result.SessionSaveErr != nil {
		// Log warning but don't fail the request
		fmt.Printf("Warning: failed to save session: %v\n", result.SessionSaveErr)
	}

	// Fail on HTTP error status codes when --fail is set
	if c.config.FailStatus && result.StatusCode >= 400 {
		return fmt.Errorf("request failed with HTTP status %d", result.StatusCode)
	}

	return nil
}

// ExecuteForGUI performs the HTTP request and returns structured response data for GUI
func (c *Client) ExecuteForGUI() (*response.ResponseData, error) {
	return c.ExecuteForGUIContext(context.Background())
}

// ExecuteForGUIContext runs the request through Do (with the GUI's response
// size limit) and converts the Result to response.ResponseData. Cancelling
// ctx aborts the request, including a response body that is still being read.
func (c *Client) ExecuteForGUIContext(ctx context.Context) (*response.ResponseData, error) {
	result, err := c.do(ctx, response.MaxResponseSize)
	if err != nil {
		return nil, err
	}

	data := response.New(c.config.Verbose).BuildData(
		result.StatusCode, result.Status, result.HeaderMap(), result.Body, result.Truncated, result.Elapsed)
	if result.SessionSaveErr != nil {
		data.Warning = fmt.Sprintf("failed to save session: %v", result.SessionSaveErr)
	}
	return data, nil
}
