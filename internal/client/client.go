// Package client handles HTTP client creation and request execution
package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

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

// executionResult carries the raw response and any non-fatal issues from the
// shared execution path.
type executionResult struct {
	req            *http.Request
	resp           *http.Response
	elapsed        time.Duration
	sessionSaveErr error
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

// doRequest sends the request and processes the session response. A session
// save failure is reported on the result, never fatal.
func (c *Client) doRequest(req *http.Request) (*executionResult, error) {
	startTime := time.Now()
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	elapsed := time.Since(startTime)

	var sessionSaveErr error
	if c.session != nil {
		sessionSaveErr = c.session.Save()
	}

	return &executionResult{req: req, resp: resp, elapsed: elapsed, sessionSaveErr: sessionSaveErr}, nil
}

// Execute performs the HTTP request and handles the response
func (c *Client) Execute() error {
	return c.ExecuteContext(context.Background())
}

// ExecuteContext is Execute with cancellation: cancelling ctx aborts the
// request, including a response body that is still being read.
func (c *Client) ExecuteContext(ctx context.Context) error {
	req, err := c.prepareRequest(ctx)
	if err != nil {
		return err
	}

	// Print request details
	response.PrintRequest(c.config.Method, c.config.URL, req.Header, c.config.Data, c.config.Verbose)

	result, err := c.doRequest(req)
	if err != nil {
		return err
	}
	defer result.resp.Body.Close()

	if result.sessionSaveErr != nil {
		// Log warning but don't fail the request
		fmt.Printf("Warning: failed to save session: %v\n", result.sessionSaveErr)
	}

	// Process and print the response
	handler := response.New(c.config.Verbose)
	if err := handler.Process(result.resp, result.elapsed); err != nil {
		return fmt.Errorf("failed to process response: %w", err)
	}

	// Fail on HTTP error status codes when --fail is set
	if c.config.FailStatus && result.resp.StatusCode >= 400 {
		return fmt.Errorf("request failed with HTTP status %d", result.resp.StatusCode)
	}

	return nil
}

// ExecuteForGUI performs the HTTP request and returns structured response data for GUI
func (c *Client) ExecuteForGUI() (*response.ResponseData, error) {
	return c.ExecuteForGUIContext(context.Background())
}

// ExecuteForGUIContext is ExecuteForGUI with cancellation: cancelling ctx
// aborts the request, including a response body that is still being read.
func (c *Client) ExecuteForGUIContext(ctx context.Context) (*response.ResponseData, error) {
	req, err := c.prepareRequest(ctx)
	if err != nil {
		return nil, err
	}

	result, err := c.doRequest(req)
	if err != nil {
		return nil, err
	}
	defer result.resp.Body.Close()

	handler := response.New(c.config.Verbose)
	data, err := handler.ProcessToStruct(result.resp, result.elapsed)
	if err != nil {
		return nil, err
	}
	if result.sessionSaveErr != nil {
		data.Warning = fmt.Sprintf("failed to save session: %v", result.sessionSaveErr)
	}
	return data, nil
}
