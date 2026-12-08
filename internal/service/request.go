package service

import (
	"fmt"
	"strings"
	"time"

	"ilo-pana/internal/client"
	"ilo-pana/internal/config"
	"ilo-pana/internal/request"
	"ilo-pana/internal/response"
	"ilo-pana/internal/variables"
)

// RequestParams holds parameters for executing an HTTP request.
type RequestParams struct {
	Method      string
	URL         string
	Body        string
	BodyFormat  config.BodyFormat // "", "raw", "multipart", "urlencoded"
	FormFields  []config.FormField
	Headers     map[string]string
	TimeoutMs   int // Timeout in milliseconds, default 30000 (30 seconds)
	SessionName string
	SessionNew  bool
	Variables   map[string]string
	Environment string // Name of the selected environment, "" for none
}

// RequestExecutor executes HTTP requests with environment and
// request-level variable expansion.
type RequestExecutor struct {
	environments *EnvironmentService

	// SessionDir overrides the session directory (default
	// ~/.ilo-pana/sessions). Tests set it to stay out of the home dir.
	SessionDir string
}

// NewRequestExecutor creates an executor backed by the given
// environment service.
func NewRequestExecutor(environments *EnvironmentService) *RequestExecutor {
	return &RequestExecutor{environments: environments}
}

// Execute executes the request described by params and returns structured
// response data for the GUI.
func (e *RequestExecutor) Execute(params RequestParams) (*response.ResponseData, error) {
	method := strings.ToUpper(params.Method)

	// Merge environment variables with request-level variables
	// (request-level variables take precedence)
	vars := make(map[string]string)
	if params.Environment != "" {
		env, err := e.environments.Load(params.Environment)
		if err != nil {
			return nil, fmt.Errorf("failed to load environment %q: %w", params.Environment, err)
		}
		for k, v := range env.Variables {
			vars[k] = v
		}
	}
	for k, v := range params.Variables {
		vars[k] = v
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
	}
	if cfg.Headers == nil {
		cfg.Headers = make(map[string]string)
	}

	c, err := client.New(cfg)
	if err != nil {
		return nil, withUndefined(fmt.Errorf("failed to create client: %w", err), &undefined)
	}

	data, err := c.ExecuteForGUI()
	if err != nil {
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

// withUndefined appends the undefined-variable note to err, since the
// response (and its Warning) is not available when the request fails.
func withUndefined(err error, undefined *variables.UndefinedSet) error {
	if warning := undefined.Warning(); warning != "" {
		return fmt.Errorf("%w (%s)", err, warning)
	}
	return err
}
