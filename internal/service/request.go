package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ilo-pana/internal/assertion"
	"ilo-pana/internal/capture"
	"ilo-pana/internal/client"
	"ilo-pana/internal/config"
	"ilo-pana/internal/curl"
	"ilo-pana/internal/request"
	"ilo-pana/internal/response"
	"ilo-pana/internal/variables"
)

// RequestParams holds parameters for executing an HTTP request.
type RequestParams struct {
	Method      string             `json:"method"`
	URL         string             `json:"url"`
	Body        string             `json:"body"`
	BodyFormat  config.BodyFormat  `json:"bodyFormat"` // "", "raw", "multipart", "urlencoded"
	FormFields  []config.FormField `json:"formFields"`
	Headers     map[string]string  `json:"headers"`
	TimeoutMs   int                `json:"timeoutMs"` // Timeout in milliseconds, default 30000 (30 seconds)
	SessionName string             `json:"sessionName"`
	SessionNew  bool               `json:"sessionNew"`
	Variables   map[string]string  `json:"variables"`
	Environment string             `json:"environment"` // Name of the selected environment, "" for none
	// RequestID identifies the request so it can be cancelled with Cancel; optional.
	RequestID string `json:"requestId"`
	// Assertions are evaluated against the response by Run, in the same
	// round trip, so the response never travels back to the backend.
	Assertions []assertion.Rule `json:"assertions"`
	// Captures take values from the response; Run reports them in
	// ExecuteResult.Captures and the caller decides what to do with them
	// (typically: set request variables for the next request).
	Captures []capture.Rule `json:"captures"`
	// Insecure skips TLS certificate verification for this request.
	Insecure bool `json:"insecure"`
	// NoFollow returns the first redirect response instead of following it.
	NoFollow bool `json:"noFollow"`
	// MaxRedirects limits the redirects followed (0 = the default of 10).
	MaxRedirects int `json:"maxRedirects"`
}

// MaxRedirectsLimit is the highest redirect limit a request may ask for.
const MaxRedirectsLimit = 50

// ExecuteResult is what Run returns: the response, the outcome of the
// request's assertions and the outcome of its captures (both in rule order;
// empty when there are none).
type ExecuteResult struct {
	Response   *response.ResponseData `json:"response"`
	Assertions []assertion.Result     `json:"assertions"`
	Captures   []capture.Result       `json:"captures"`
}

// Run executes the request like Execute, evaluates params.Assertions against
// the response and applies params.Captures to it. Assertions and captures
// run for every HTTP status (a 401 can carry a value too); when the request
// itself fails (connection, timeout, cancellation) there is no response and
// Run returns the error instead.
func (e *RequestExecutor) Run(ctx context.Context, params RequestParams) (*ExecuteResult, error) {
	data, err := e.Execute(ctx, params)
	if err != nil {
		return nil, err
	}
	results := assertion.Evaluate(data, params.Assertions)
	if results == nil {
		results = []assertion.Result{}
	}
	_, captures := capture.Extract(captureInput(data), params.Captures)
	if captures == nil {
		captures = []capture.Result{}
	}
	return &ExecuteResult{Response: data, Assertions: results, Captures: captures}, nil
}

// captureInput presents a response to the capture package: status, headers
// in received order and the raw body bytes (decoded from base64 for binary
// content).
func captureInput(data *response.ResponseData) capture.Input {
	in := capture.Input{StatusCode: data.StatusCode}
	for _, h := range data.Headers {
		in.Headers = append(in.Headers, capture.Header{Name: h.Name, Value: h.Value})
	}
	if data.IsBinary {
		if raw, err := base64.StdEncoding.DecodeString(data.BodyBase64); err == nil {
			in.Body = raw
		}
	} else {
		in.Body = []byte(data.Body)
	}
	return in
}

// RequestExecutor executes HTTP requests with environment and
// request-level variable expansion.
type RequestExecutor struct {
	environments *EnvironmentService

	// SessionDir overrides the session directory (default
	// ~/.ilo-pana/sessions). Tests set it to stay out of the home dir.
	SessionDir string

	mu       sync.Mutex
	inflight map[string]context.CancelFunc
}

// ErrRequestCancelled is returned by Execute when the request was cancelled.
// Its message is matched by the frontend ("request cancelled").
var ErrRequestCancelled = errors.New("request cancelled")

// track registers a cancellable request under id. The returned release func
// unregisters it and must be called when the request is done.
func (e *RequestExecutor) track(ctx context.Context, id string) (context.Context, func(), error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, busy := e.inflight[id]; busy {
		return nil, nil, fmt.Errorf("request id %q is already in use", id)
	}
	if e.inflight == nil {
		e.inflight = make(map[string]context.CancelFunc)
	}
	ctx, cancel := context.WithCancel(ctx)
	e.inflight[id] = cancel
	return ctx, func() {
		e.mu.Lock()
		delete(e.inflight, id)
		e.mu.Unlock()
		cancel()
	}, nil
}

// Cancel aborts the in-flight request registered under id. It reports whether
// such a request was running.
func (e *RequestExecutor) Cancel(id string) bool {
	e.mu.Lock()
	cancel, ok := e.inflight[id]
	e.mu.Unlock()
	if ok {
		cancel()
	}
	return ok
}

// NewRequestExecutor creates an executor backed by the given
// environment service.
func NewRequestExecutor(environments *EnvironmentService) *RequestExecutor {
	return &RequestExecutor{environments: environments}
}

// Execute executes the request described by params and returns structured
// response data for the GUI. Cancelling ctx, or calling Cancel with
// params.RequestID, aborts the request with ErrRequestCancelled.
func (e *RequestExecutor) Execute(ctx context.Context, params RequestParams) (*response.ResponseData, error) {
	if params.RequestID != "" {
		var release func()
		var err error
		ctx, release, err = e.track(ctx, params.RequestID)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	method := strings.ToUpper(params.Method)

	vars, err := e.mergeVariables(params.Environment, params.Variables)
	if err != nil {
		return nil, err
	}

	// Expand {{VAR}} variables in URL, headers, body and form fields. The
	// expander never reads the process environment: collections and imported
	// specs are untrusted templates and must not be able to exfiltrate
	// secrets such as {{AWS_SECRET_ACCESS_KEY}}. Variables that remain
	// undefined are reported to the caller.
	expander := variables.NewIsolated()
	expander.SetAll(vars)
	var undefined variables.UndefinedSet
	expandedURL := expander.ExpandReport(params.URL, undefined.Add)
	expandedHeaders := expander.ExpandHeadersReport(params.Headers, undefined.Add)
	expandedBody := expander.ExpandReport(params.Body, undefined.Add)
	// Copy the fields: the caller's slice must stay untouched.
	var expandedFields []config.FormField
	if params.FormFields != nil {
		expandedFields = make([]config.FormField, len(params.FormFields))
		for i, field := range params.FormFields {
			field.Value = expander.ExpandReport(field.Value, undefined.Add)
			field.FileName = expander.ExpandReport(field.FileName, undefined.Add)
			expandedFields[i] = field
		}
	}

	// Validate. The URL is validated (once) by request.Build in the client.
	if err := request.ValidateMethod(method); err != nil {
		return nil, withUndefined(err, &undefined)
	}

	// Default timeout to 30 seconds if not specified
	timeout := 30 * time.Second
	if params.TimeoutMs > 0 {
		// Max timeout is 5 minutes
		if params.TimeoutMs > 300000 {
			params.TimeoutMs = 300000
		}
		timeout = time.Duration(params.TimeoutMs) * time.Millisecond
	}

	if params.MaxRedirects < 0 || params.MaxRedirects > MaxRedirectsLimit {
		return nil, withUndefined(fmt.Errorf("max redirects must be between 0 and %d", MaxRedirectsLimit), &undefined)
	}

	cfg := &config.Config{
		Method:         method,
		URL:            expandedURL,
		Data:           expandedBody,
		BodyFormat:     params.BodyFormat,
		FormFields:     expandedFields,
		Headers:        expandedHeaders,
		Timeout:        timeout,
		Verbose:        false,
		SessionName:    params.SessionName,
		SessionDir:     e.SessionDir,
		SessionNew:     params.SessionNew,
		SessionHeaders: false,
		Variables:      params.Variables,
		Transport: config.TransportOptions{
			Insecure:     params.Insecure,
			NoFollow:     params.NoFollow,
			MaxRedirects: params.MaxRedirects,
		},
	}
	if cfg.Headers == nil {
		cfg.Headers = make(map[string]string)
	}

	c, err := client.New(cfg)
	if err != nil {
		return nil, withUndefined(fmt.Errorf("failed to create client: %w", err), &undefined)
	}
	// A request with transport options owns its transport; release its idle
	// connections when the request is done.
	defer c.Close()

	data, err := c.ExecuteForGUIContext(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, ErrRequestCancelled
		}
		return nil, withUndefined(err, &undefined)
	}
	if warning := undefined.Warning(); warning != "" {
		if data.Warning != "" {
			warning += "; " + data.Warning
		}
		data.Warning = warning
	}
	return data, nil
}

// mergeVariables merges the selected environment's variables with
// request-level variables (request-level variables take precedence).
func (e *RequestExecutor) mergeVariables(environment string, requestVars map[string]string) (map[string]string, error) {
	vars := make(map[string]string)
	if environment != "" {
		env, err := e.environments.Load(environment)
		if err != nil {
			return nil, fmt.Errorf("failed to load environment %q: %w", environment, err)
		}
		for k, v := range env.Variables {
			vars[k] = v
		}
	}
	for k, v := range requestVars {
		vars[k] = v
	}
	return vars, nil
}

// CurlParams is the request state "Copy as cURL" renders. Variables and the
// selected environment are resolved before rendering, so the command is what
// would actually be sent.
type CurlParams struct {
	Method      string             `json:"method"`
	URL         string             `json:"url"`
	Headers     map[string]string  `json:"headers"`
	Body        string             `json:"body"`
	BodyFormat  config.BodyFormat  `json:"bodyFormat"`
	FormFields  []config.FormField `json:"formFields"`
	Environment string             `json:"environment"`
	Variables   map[string]string  `json:"variables"`
}

// GenerateCurl renders params as a curl command. {{VAR}} placeholders are
// resolved from the environment and request variables only (never from the
// process environment); undefined ones stay literal.
func (e *RequestExecutor) GenerateCurl(params CurlParams) (string, error) {
	vars, err := e.mergeVariables(params.Environment, params.Variables)
	if err != nil {
		return "", err
	}
	expander := variables.NewIsolated()
	expander.SetAll(vars)

	fields := make([]config.FormField, len(params.FormFields))
	for i, f := range params.FormFields {
		f.Value = expander.Expand(f.Value)
		f.FileName = expander.Expand(f.FileName)
		fields[i] = f
	}
	return curl.Generate(curl.Request{
		Method:     params.Method,
		URL:        expander.Expand(params.URL),
		Headers:    expander.ExpandHeadersReport(params.Headers, nil),
		Body:       expander.Expand(params.Body),
		BodyFormat: params.BodyFormat,
		FormFields: fields,
	})
}

// withUndefined appends the undefined-variable note to err, since the
// response (and its Warning) is not available when the request fails.
func withUndefined(err error, undefined *variables.UndefinedSet) error {
	if warning := undefined.Warning(); warning != "" {
		return fmt.Errorf("%w (%s)", err, warning)
	}
	return err
}
