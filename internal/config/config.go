// Package config handles command-line flag parsing and configuration
package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ilo-pana/internal/assertion"
	"ilo-pana/internal/capture"
	"ilo-pana/internal/env"
	"ilo-pana/internal/session"
	"ilo-pana/internal/variables"
)

// FormField is a single entry of a form body (multipart or urlencoded).
type FormField struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	IsFile      bool   `json:"isFile"`
	FileName    string `json:"fileName"`
	FileContent []byte `json:"fileContent"`
	ContentType string `json:"contentType"`
}

// BodyFormat identifies how the request body is encoded.
type BodyFormat string

// Supported body formats. The zero value ("") behaves like raw.
const (
	BodyFormatRaw        BodyFormat = "raw"
	BodyFormatMultipart  BodyFormat = "multipart"
	BodyFormatURLEncoded BodyFormat = "urlencoded"
)

// Valid reports whether f is a known body format. The empty string is treated
// as raw and therefore valid.
func (f BodyFormat) Valid() bool {
	switch f {
	case "", BodyFormatRaw, BodyFormatMultipart, BodyFormatURLEncoded:
		return true
	}
	return false
}

// Methods lists the HTTP methods accepted by -X, in the order shown in help.
// It is the single source for request.ValidMethods.
var Methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE", "CONNECT"}

// TransportOptions configures TLS, proxying, redirects and connection
// handling. The zero value means: verify certificates with the system roots,
// use the proxy from the environment, follow up to 10 redirects, default
// dial timeout, HTTP/2 when the server offers it.
type TransportOptions struct {
	Insecure       bool          // skip TLS certificate verification (-k)
	CACertFile     string        // PEM bundle replacing the system roots (--cacert)
	ClientCertFile string        // client certificate for mutual TLS (--cert)
	ClientKeyFile  string        // its private key; defaults to the cert file (--key)
	ProxyURL       string        // explicit proxy; "" keeps the environment proxy (--proxy)
	MaxRedirects   int           // redirect limit; 0 = default (10)
	NoFollow       bool          // return the first redirect response as is
	ConnectTimeout time.Duration // limit for establishing the TCP connection; 0 = default
	HTTP1Only      bool          // never negotiate HTTP/2 (--http1.1)
}

// Config holds all configuration for an HTTP request
type Config struct {
	Method         string
	URL            string
	Headers        map[string]string
	Data           string
	BodyFormat     BodyFormat  // "", "raw", "multipart", "urlencoded"
	FormFields     []FormField // used when BodyFormat is multipart or urlencoded
	Timeout        time.Duration
	Verbose        bool
	Variables      map[string]string
	SessionName    string
	SessionDir     string // session directory override; "" = ~/.ilo-pana/sessions
	SessionNew     bool
	SessionHeaders bool
	FailStatus     bool
	Transport      TransportOptions
	Assertions     []assertion.Rule // --assert checks evaluated against the response
	Captures       []capture.Rule   // --capture values taken from the response
	AssertList     bool             // --assert-list: print the kinds and exit
	Timing         bool             // print a timing breakdown
	Silent         bool             // suppress diagnostics on stderr (-s)
	Include        bool             // write the status line and response headers to stdout (-i)
	OutputFile     string           // write the response body to this file instead of stdout (-o)
	Raw            bool             // never pretty-print the body
	ShowVersion    bool             // --version was given; no request is made
}

// headerList implements flag.Value to accumulate multiple -H flag values
type headerList []string

// String returns the string representation of the header list
func (h *headerList) String() string {
	return strings.Join(*h, ", ")
}

// Set appends a new header to the list
func (h *headerList) Set(value string) error {
	if value == "" {
		return errors.New("header value cannot be empty")
	}
	*h = append(*h, value)
	return nil
}

// varList implements flag.Value to accumulate multiple -var flag values
type varList []string

// String returns the string representation of the variable list
func (v *varList) String() string {
	return strings.Join(*v, ", ")
}

// Set appends a new variable to the list
func (v *varList) Set(value string) error {
	if value == "" {
		return errors.New("variable value cannot be empty")
	}
	*v = append(*v, value)
	return nil
}

// ErrUsage marks errors caused by invalid command-line arguments. The error
// and the usage text have already been written to the stderr writer passed
// to ParseWith, so callers typically exit with status 2 without further
// output.
var ErrUsage = errors.New("invalid command-line arguments")

// ErrHelp is returned by ParseWith when -h/-help/--help was given. Nothing
// has been printed; callers print Usage to stdout and exit 0.
var ErrHelp = flag.ErrHelp

// cliFlags groups the flag values of a single ParseWith call. A fresh set is
// built per call so the parser is re-entrant and safe for parallel use.
type cliFlags struct {
	fs             *flag.FlagSet
	method         *string
	headers        headerList
	vars           varList
	bodyParts      []bodyPart
	basicAuth      *string
	bearer         *string
	timeout        *time.Duration
	verbose        *bool
	envFile        *string
	sessionName    *string
	sessionNew     *bool
	sessionHeaders *bool
	failStatus     *bool
	timing         *bool
	silent         *bool
	asserts        assertList
	captures       captureList
	sessionDir     *string
	assertListFlag *bool
	insecure       *bool
	caCert         *string
	clientCert     *string
	clientKey      *string
	proxy          *string
	maxRedirs      *int
	noFollow       *bool
	connectTimeout *connectTimeout
	http1          *bool
	include        *bool
	output         *string
	raw            *bool
	version        *bool
}

// parse parses args, continuing after each positional argument so flags may
// follow the URL (curl style: `ilo-pana https://x -X POST`). It returns the
// positional arguments. Everything after a literal "--" is positional.
func (f *cliFlags) parse(args []string) ([]string, error) {
	var positionals []string
	for {
		if err := f.fs.Parse(args); err != nil {
			return nil, err
		}
		rest := f.fs.Args()
		if len(rest) == 0 {
			return positionals, nil
		}
		if f.endedByDoubleDash(args, len(args)-len(rest)) {
			return append(positionals, rest...), nil
		}
		positionals = append(positionals, rest[0])
		args = rest[1:]
	}
}

// endedByDoubleDash reports whether the flag package stopped after consuming
// a "--" terminator (as opposed to "--" being the value of a flag such as
// `-d --`). consumed is the number of leading args the parser used.
func (f *cliFlags) endedByDoubleDash(args []string, consumed int) bool {
	for i := 0; i < consumed; i++ {
		arg := args[i]
		if arg == "--" {
			return true
		}
		name := strings.TrimLeft(arg, "-")
		if strings.Contains(name, "=") {
			continue
		}
		if fl := f.fs.Lookup(name); fl != nil {
			if b, ok := fl.Value.(interface{ IsBoolFlag() bool }); !ok || !b.IsBoolFlag() {
				i++ // the next arg is this flag's value
			}
		}
	}
	return false
}

// ParseWith parses command-line flags from args and returns a Config.
// Flags may appear before and after the URL. Diagnostics (flag errors, usage,
// warnings) are written to stderr.
// The function is re-entrant: it can be called multiple times from the same
// process without interfering with the global flag.CommandLine.
func ParseWith(args []string, stderr io.Writer) (*Config, error) {
	return ParseWithStdin(args, stderr, os.Stdin)
}

// ParseWithStdin is ParseWith with an explicit standard input, which `-d @-`
// and friends read from.
func ParseWithStdin(args []string, stderr io.Writer, stdin io.Reader) (*Config, error) {
	flags := newFlags(stderr)
	positionals, err := flags.parse(args)
	if err != nil {
		if errors.Is(err, ErrHelp) {
			return nil, ErrHelp
		}
		// The flag package already printed the error itself.
		printUsage(stderr, flags.fs)
		return nil, fmt.Errorf("%w: %s", ErrUsage, err)
	}

	if *flags.version {
		return &Config{ShowVersion: true}, nil
	}
	if *flags.assertListFlag {
		return &Config{AssertList: true}, nil
	}

	if len(positionals) < 1 {
		return nil, errors.New("URL is required")
	}
	if len(positionals) > 1 {
		return nil, usageError(stderr, flags.fs, "unexpected extra arguments after the URL: %s (flags must start with '-'; quote values that contain spaces)", strings.Join(positionals[1:], " "))
	}
	if *flags.timeout < 0 {
		return nil, usageError(stderr, flags.fs, "invalid -timeout %s: must not be negative", *flags.timeout)
	}

	rules := make([]assertion.Rule, 0, len(flags.asserts))
	for _, spec := range flags.asserts {
		rule, err := assertion.ParseSpec(spec)
		if err != nil {
			return nil, usageError(stderr, flags.fs, "%s", err)
		}
		rules = append(rules, rule)
	}
	captureRules := make([]capture.Rule, 0, len(flags.captures))
	for _, spec := range flags.captures {
		rule, err := capture.ParseSpec(spec)
		if err != nil {
			return nil, usageError(stderr, flags.fs, "%s", err)
		}
		captureRules = append(captureRules, rule)
	}
	transport, err := flags.transportOptions()
	if err != nil {
		return nil, usageError(stderr, flags.fs, "%s", err)
	}
	if *flags.basicAuth != "" && *flags.bearer != "" {
		return nil, usageError(stderr, flags.fs, "-u and --oauth2-bearer cannot be combined")
	}
	reqBody, err := resolveBody(flags.bodyParts, stdin)
	if err != nil {
		var usage *bodyUsageError
		if errors.As(err, &usage) {
			return nil, usageError(stderr, flags.fs, "%s", usage.msg)
		}
		return nil, err
	}

	targetURL := positionals[0]

	// Warnings are diagnostics: -s silences them.
	warn := stderr
	if *flags.silent {
		warn = io.Discard
	}

	// Load environment variables
	envLoader := env.NewLoader()

	// An explicit --env-file must exist; the implicit ./.env is optional.
	// A broken .env is a warning, not a hard error, for the same reason.
	envFilePath := *flags.envFile
	if envFilePath == "" {
		if err := envLoader.LoadDefault(); err != nil {
			diagf(warn, "Warning: failed to load .env: %v\n", err)
		}
	} else {
		if err := envLoader.Load(envFilePath); err != nil {
			return nil, fmt.Errorf("failed to load env file: %w", err)
		}
	}

	// Parse command-line variables
	cliVars, err := variables.ParseVariables(flags.vars)
	if err != nil {
		return nil, fmt.Errorf("failed to parse variables: %w", err)
	}

	// Combine variables: -var beats session variables, which beat the env
	// file; the expander falls back to the system environment last. A
	// session that is reset (--session-new) contributes nothing. Problems
	// with the session itself (corrupt file, bad name) are reported by the
	// client when it opens the session, so they are not repeated here.
	allVars := envLoader.GetVariables()
	if *flags.sessionName != "" && !*flags.sessionNew {
		if sessionVars, err := session.LoadVariables(*flags.sessionDir, *flags.sessionName); err == nil {
			for k, v := range sessionVars {
				allVars[k] = v
			}
		}
	}
	for k, v := range cliVars {
		allVars[k] = v
	}

	// Create variable expander
	expander := variables.New()
	expander.SetAll(allVars)

	// Expand variables in URL, headers and body, warning once per
	// undefined variable.
	var undefined variables.UndefinedSet
	expandedURL := expander.ExpandReport(targetURL, undefined.Add)

	parsedHeaders, err := parseHeaders(flags.headers, warn)
	if err != nil {
		return nil, fmt.Errorf("failed to parse headers: %w", err)
	}
	expandedHeaders := expander.ExpandHeadersReport(parsedHeaders, undefined.Add)
	// Variables are expanded in text bodies; binary data is left alone.
	expandedData := reqBody.Data
	if utf8.ValidString(expandedData) {
		expandedData = expander.ExpandReport(expandedData, undefined.Add)
	}
	expandedFields := expandFields(reqBody.Fields, func(s string) string { return expander.ExpandReport(s, undefined.Add) })
	basic := expander.ExpandReport(*flags.basicAuth, undefined.Add)
	bearer := expander.ExpandReport(*flags.bearer, undefined.Add)

	for _, name := range undefined.Names() {
		diagf(warn, "Warning: undefined variable: %s\n", name)
	}

	// Like curl, a body implies POST unless -X says otherwise, and a raw
	// body gets a Content-Type unless one was given. (Form bodies get theirs
	// when the request is built.)
	method := strings.ToUpper(*flags.method)
	if method == "" {
		method = "GET"
		if reqBody.Set {
			method = "POST"
		}
	}
	if reqBody.JSON {
		setHeaderDefault(expandedHeaders, "Content-Type", "application/json")
		setHeaderDefault(expandedHeaders, "Accept", "application/json")
	} else if expandedData != "" {
		setHeaderDefault(expandedHeaders, "Content-Type", defaultContentType(expandedData))
	}
	// An explicit -H Authorization wins over -u / --oauth2-bearer.
	switch {
	case *flags.basicAuth != "":
		setHeaderDefault(expandedHeaders, "Authorization", basicAuth(basic))
	case *flags.bearer != "":
		setHeaderDefault(expandedHeaders, "Authorization", "Bearer "+bearer)
	}

	return &Config{
		Method:         method,
		URL:            expandedURL,
		Headers:        expandedHeaders,
		Data:           expandedData,
		BodyFormat:     reqBody.Format,
		FormFields:     expandedFields,
		Timeout:        *flags.timeout,
		Transport:      transport,
		Assertions:     rules,
		Captures:       captureRules,
		Verbose:        *flags.verbose,
		Variables:      allVars,
		SessionName:    *flags.sessionName,
		SessionDir:     *flags.sessionDir,
		SessionNew:     *flags.sessionNew,
		SessionHeaders: *flags.sessionHeaders,
		FailStatus:     *flags.failStatus,
		Timing:         *flags.timing,
		Silent:         *flags.silent,
		Include:        *flags.include,
		OutputFile:     *flags.output,
		Raw:            *flags.raw,
	}, nil
}

// assertList implements flag.Value to accumulate --assert specs.
type assertList []string

func (a *assertList) String() string { return strings.Join(*a, ", ") }

func (a *assertList) Set(value string) error {
	if value == "" {
		return errors.New("assertion cannot be empty")
	}
	*a = append(*a, value)
	return nil
}

// captureList implements flag.Value to accumulate --capture specs.
type captureList []string

func (c *captureList) String() string { return strings.Join(*c, ", ") }

func (c *captureList) Set(value string) error {
	if value == "" {
		return errors.New("capture cannot be empty")
	}
	*c = append(*c, value)
	return nil
}

// connectTimeout is a flag.Value that accepts a Go duration ("5s") or a
// plain number of seconds ("2.5"), like curl.
type connectTimeout time.Duration

func (c *connectTimeout) String() string { return time.Duration(*c).String() }

func (c *connectTimeout) Set(value string) error {
	if d, err := time.ParseDuration(value); err == nil {
		*c = connectTimeout(d)
		return nil
	}
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fmt.Errorf("invalid duration %q (use e.g. 5s or 2.5)", value)
	}
	*c = connectTimeout(time.Duration(seconds * float64(time.Second)))
	return nil
}

// transportOptions validates and collects the TLS, proxy and redirect flags.
func (f *cliFlags) transportOptions() (TransportOptions, error) {
	opts := TransportOptions{
		Insecure:       *f.insecure,
		CACertFile:     *f.caCert,
		ClientCertFile: *f.clientCert,
		ClientKeyFile:  *f.clientKey,
		ProxyURL:       *f.proxy,
		NoFollow:       *f.noFollow,
		ConnectTimeout: time.Duration(*f.connectTimeout),
		HTTP1Only:      *f.http1,
	}
	if opts.ClientKeyFile != "" && opts.ClientCertFile == "" {
		return opts, errors.New("--key requires --cert")
	}
	if opts.ConnectTimeout < 0 {
		return opts, errors.New("invalid --connect-timeout: must not be negative")
	}
	switch n := *f.maxRedirs; {
	case n < 0:
		return opts, errors.New("invalid --max-redirs: must not be negative")
	case n == 0:
		opts.NoFollow = true
	case n != 10:
		opts.MaxRedirects = n
	}
	if opts.ProxyURL != "" {
		u, err := url.Parse(opts.ProxyURL)
		if err != nil || u.Host == "" {
			return opts, fmt.Errorf("invalid --proxy %q: expected a URL such as http://host:3128", opts.ProxyURL)
		}
		switch u.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return opts, fmt.Errorf("invalid --proxy %q: unsupported scheme %q (use http, https or socks5)", opts.ProxyURL, u.Scheme)
		}
	}
	return opts, nil
}

// defaultContentType picks the Content-Type for a -d body without one:
// JSON when the body is valid JSON, form-urlencoded otherwise (like curl).
func defaultContentType(body string) string {
	if json.Valid([]byte(body)) {
		return "application/json"
	}
	return "application/x-www-form-urlencoded"
}

// setHeaderDefault sets a header unless one with that name (any case) exists.
func setHeaderDefault(headers map[string]string, name, value string) {
	if !hasHeader(headers, name) {
		headers[name] = value
	}
}

// hasHeader reports whether headers contains name (case-insensitive).
func hasHeader(headers map[string]string, name string) bool {
	for k := range headers {
		if strings.EqualFold(k, name) {
			return true
		}
	}
	return false
}

// diagf writes a diagnostic line. Failing to write a diagnostic is not an
// error worth reporting.
func diagf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// usageError prints a message plus the usage text to w and returns an
// ErrUsage-wrapped error.
func usageError(w io.Writer, fs *flag.FlagSet, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	diagf(w, "Error: %s\n\n", msg)
	printUsage(w, fs)
	return fmt.Errorf("%w: %s", ErrUsage, msg)
}

// Usage writes the full CLI usage message to w.
func Usage(w io.Writer) {
	printUsage(w, newFlags(w).fs)
}

// newFlags builds a FlagSet with all CLI flags registered. It uses a local
// FlagSet so the parser has no dependency on the process-global
// flag.CommandLine and can run repeatedly in one process. The FlagSet's own
// Usage is a no-op: ParseWith and Usage print the usage text themselves so
// that -h can go to stdout and errors to stderr.
func newFlags(output io.Writer) *cliFlags {
	fs := flag.NewFlagSet("ilo-pana", flag.ContinueOnError)
	fs.SetOutput(output)
	fs.Usage = func() {}
	f := &cliFlags{
		fs:             fs,
		silent:         new(bool),
		connectTimeout: new(connectTimeout),
		maxRedirs:      new(int),
		include:        new(bool),
		output:         new(string),
		method:         fs.String("X", "", "HTTP method: "+strings.Join(Methods, ", ")+" (default GET, or POST when a body is given)"),
		basicAuth:      fs.String("u", "", "Basic authentication as user:password (or just user for an empty password)"),
		bearer:         fs.String("oauth2-bearer", "", "Send TOKEN as an Authorization: Bearer header"),
		timeout:        fs.Duration("timeout", 30*time.Second, "Request timeout (0 = none)"),
		verbose:        fs.Bool("v", false, "Verbose: show secrets in headers unmasked and the timing breakdown"),
		envFile:        fs.String("env-file", "", "Path to environment file; must exist (default: ./.env if it exists)"),
		sessionName:    fs.String("session", "", "Session name for persistent cookies and headers (created on first use)"),
		sessionNew:     fs.Bool("session-new", false, "Reset the session before use: discard its stored cookies and headers"),
		sessionHeaders: fs.Bool("session-save-headers", false, "Save custom headers to session"),
		failStatus:     fs.Bool("fail", false, "Exit with a non-zero status code if the HTTP response is 4xx or 5xx (like curl --fail)"),
		raw:            fs.Bool("raw", false, "Never pretty-print the body (it is only pretty-printed when stdout is a terminal)"),
		timing:         fs.Bool("timing", false, "Show a timing breakdown (DNS, connect, TLS, first byte, download, total); also shown with -v"),
		version:        fs.Bool("version", false, "Print version information and exit"),
	}
	fs.Var(bodyFlag{&f.bodyParts, partData}, "d", "Request body data; repeatable (joined with '&'). @file reads a file and strips newlines, @- reads stdin. Sets Content-Type to application/json when the body is valid JSON, else application/x-www-form-urlencoded, unless -H gives one")
	fs.Var(bodyFlag{&f.bodyParts, partBinary}, "data-binary", "Like -d, but @file and @- are sent verbatim (newlines kept)")
	fs.Var(bodyFlag{&f.bodyParts, partRaw}, "data-raw", "Like -d, but without any @ handling")
	fs.Var(bodyFlag{&f.bodyParts, partJSON}, "json", "Send DATA (or @file) as the body with Content-Type and Accept application/json; implies POST")
	fs.Var(bodyFlag{&f.bodyParts, partForm}, "F", "Multipart form field key=value or key=@path[;type=MIME][;filename=NAME]; repeatable; implies POST")
	fs.Var(bodyFlag{&f.bodyParts, partURLEncode}, "data-urlencode", "URL-encoded form field name=content or name@file; repeatable; implies POST")
	f.insecure = fs.Bool("k", false, "Skip TLS certificate verification (insecure)")
	fs.BoolVar(f.insecure, "insecure", false, "Same as -k")
	f.caCert = fs.String("cacert", "", "PEM file with the CA certificates to trust, instead of the system's")
	f.clientCert = fs.String("cert", "", "Client certificate (PEM) for mutual TLS")
	f.clientKey = fs.String("key", "", "Private key (PEM) for --cert (default: the --cert file)")
	f.proxy = fs.String("proxy", "", "Proxy URL (http, https or socks5); default: the HTTP(S)_PROXY environment")
	fs.IntVar(f.maxRedirs, "max-redirs", 10, "Maximum number of redirects to follow; 0 follows none")
	f.noFollow = fs.Bool("no-follow", false, "Do not follow redirects (same as --max-redirs 0)")
	fs.Var(f.connectTimeout, "connect-timeout", "Limit for establishing the connection, e.g. 5s (a bare number is seconds)")
	f.http1 = fs.Bool("http1.1", false, "Use HTTP/1.1 only, never HTTP/2")
	fs.Var(&f.asserts, "assert", "Check the response, e.g. status_equals:200, json_path_equals:data.id=42, header_exists:Content-Type, response_time_below:500; repeatable; exit code 5 when one fails (see --assert-list)")
	fs.Var(&f.captures, "capture", "Capture a value from the response as variable NAME=SOURCE:EXPR (json:PATH, header:NAME, status, regex:PATTERN), e.g. TOKEN=json:access_token; repeatable. With --session the values are stored in the session and usable as {{NAME}} in later requests")
	f.sessionDir = fs.String("session-dir", "", "Directory for session files (default: ~/.ilo-pana/sessions; the session subcommands always use the default)")
	f.assertListFlag = fs.Bool("assert-list", false, "List the --assert kinds with their syntax and exit")
	fs.BoolVar(f.silent, "s", false, "Silent: no request/response details, warnings or timing on stderr (errors are still shown)")
	fs.BoolVar(f.silent, "silent", false, "Same as -s")
	fs.BoolVar(f.include, "i", false, "Include the status line and response headers in stdout, before the body")
	fs.BoolVar(f.include, "include", false, "Same as -i")
	fs.StringVar(f.output, "o", "", "Write the response body to FILE (overwritten) instead of stdout")
	fs.StringVar(f.output, "output", "", "Same as -o")
	fs.Var(&f.headers, "H", "HTTP headers (format: 'Key: Value'), can be specified multiple times. A Host header sets the request's Host")
	fs.Var(&f.vars, "var", "Variables (format: 'key=value'), can be specified multiple times")
	return f
}

// printUsage writes the usage text for fs to w.
func printUsage(output io.Writer, fs *flag.FlagSet) {
	var b strings.Builder
	fmt.Fprintf(&b, "Usage: %s [OPTIONS] URL\n", fs.Name())
	fmt.Fprintf(&b, "       %s session <list|show|clear> ...\n\n", fs.Name())
	fmt.Fprintf(&b, "A simple and secure API testing tool\n\n")
	fmt.Fprintf(&b, "Options (may appear before or after the URL):\n")
	fs.SetOutput(&b)
	fs.PrintDefaults()
	fs.SetOutput(output)
	fmt.Fprintf(&b, "\nAssertions (--assert KIND:TARGET[=EXPECTED], repeatable):\n")
	fmt.Fprintf(&b, "  Everything after the first ':' belongs to the check. Kinds that compare a value\n")
	fmt.Fprintf(&b, "  (json_path_equals, header_equals, ...) split it at the first '=': TARGET before,\n")
	fmt.Fprintf(&b, "  EXPECTED after; write \\= for a literal '=' in TARGET. Other kinds take the whole\n")
	fmt.Fprintf(&b, "  text as TARGET. Results go to stderr (also with -s); a failed check exits with 5.\n")
	fmt.Fprintf(&b, "  Run --assert-list for all kinds.\n")
	fmt.Fprintf(&b, "\nVariables and request chaining:\n")
	fmt.Fprintf(&b, "  {{NAME}} in the URL, headers and body is replaced by, in order of precedence:\n")
	fmt.Fprintf(&b, "  -var, session variables, --env-file (or ./.env), the system environment.\n")
	fmt.Fprintf(&b, "  --capture NAME=SOURCE:EXPR takes a value from the response (SOURCE is json,\n")
	fmt.Fprintf(&b, "  header, status or regex); with --session it is stored in the session, so later\n")
	fmt.Fprintf(&b, "  requests with the same --session can use {{NAME}}. Secret-looking names\n")
	fmt.Fprintf(&b, "  (token, secret, password, key, credential) are masked on stderr unless -v.\n")
	fmt.Fprintf(&b, "\nOutput:\n")
	fmt.Fprintf(&b, "  stdout carries only the response body (pretty-printed JSON only on a terminal,\n")
	fmt.Fprintf(&b, "  or with -i the status line and headers first). The request, response status and\n")
	fmt.Fprintf(&b, "  headers, warnings and timing go to stderr; -s silences them. Secret header values\n")
	fmt.Fprintf(&b, "  are masked unless -v is given.\n")
	fmt.Fprintf(&b, "\nExit codes:\n")
	fmt.Fprintf(&b, "  0   success\n")
	fmt.Fprintf(&b, "  1   other error\n")
	fmt.Fprintf(&b, "  2   invalid command-line usage\n")
	fmt.Fprintf(&b, "  3   connection, DNS or TLS failure\n")
	fmt.Fprintf(&b, "  4   timeout\n")
	fmt.Fprintf(&b, "  5   an --assert check failed\n")
	fmt.Fprintf(&b, "  22  HTTP status >= 400 with --fail (like curl)\n")
	fmt.Fprintf(&b, "\nExamples:\n")
	fmt.Fprintf(&b, "  # Simple GET request\n")
	fmt.Fprintf(&b, "  ilo-pana https://api.example.com/users\n\n")
	fmt.Fprintf(&b, "  # POST request with JSON data (-d implies POST)\n")
	fmt.Fprintf(&b, "  ilo-pana -d '{\"name\":\"test\"}' https://api.example.com/users\n\n")
	fmt.Fprintf(&b, "  # Body from a file or stdin, JSON shortcut, form uploads\n")
	fmt.Fprintf(&b, "  ilo-pana -d @body.json https://api.example.com/users\n")
	fmt.Fprintf(&b, "  echo '{\"a\":1}' | ilo-pana --data-binary @- https://api.example.com/users\n")
	fmt.Fprintf(&b, "  ilo-pana --json '{\"name\":\"test\"}' https://api.example.com/users\n")
	fmt.Fprintf(&b, "  ilo-pana -F name=test -F 'avatar=@me.png;type=image/png' https://api.example.com/upload\n")
	fmt.Fprintf(&b, "  ilo-pana --data-urlencode 'q=a b&c' https://api.example.com/search\n\n")
	fmt.Fprintf(&b, "  # Authentication\n")
	fmt.Fprintf(&b, "  ilo-pana -u alice:secret https://api.example.com/me\n")
	fmt.Fprintf(&b, "  ilo-pana --oauth2-bearer \"$TOKEN\" https://api.example.com/me\n\n")
	fmt.Fprintf(&b, "  # Multiple headers\n")
	fmt.Fprintf(&b, "  ilo-pana -H 'Authorization: Bearer token' -H 'Accept: application/json' https://api.example.com/protected\n\n")
	fmt.Fprintf(&b, "  # With variables\n")
	fmt.Fprintf(&b, "  ilo-pana -var BASE_URL=https://api.example.com -var TOKEN=abc123 '{{BASE_URL}}/users'\n\n")
	fmt.Fprintf(&b, "  # Using environment file\n")
	fmt.Fprintf(&b, "  ilo-pana --env-file .env.dev '{{BASE_URL}}/api/{{VERSION}}/users'\n\n")
	fmt.Fprintf(&b, "  # Using sessions\n")
	fmt.Fprintf(&b, "  ilo-pana --session dev --session-new https://api.example.com/login\n\n")
	fmt.Fprintf(&b, "  # Custom timeout\n")
	fmt.Fprintf(&b, "  ilo-pana -timeout 10s https://slow-api.example.com/endpoint\n\n")
	fmt.Fprintf(&b, "  # Fail on HTTP error status\n")
	fmt.Fprintf(&b, "  ilo-pana --fail https://api.example.com/endpoint\n\n")
	fmt.Fprintf(&b, "  # Check the response in CI (exit code 5 when a check fails)\n")
	fmt.Fprintf(&b, "  ilo-pana -s --assert status_equals:200 --assert 'json_path_equals:data.id=42' \\\n")
	fmt.Fprintf(&b, "    --assert response_time_below:500 https://api.example.com/items/42\n\n")
	fmt.Fprintf(&b, "  # Chain requests: log in, then use the captured token\n")
	fmt.Fprintf(&b, "  ilo-pana --session ci --capture TOKEN=json:access_token -d '{\"user\":\"a\"}' https://api.example.com/login\n")
	fmt.Fprintf(&b, "  ilo-pana --session ci -H 'Authorization: Bearer {{TOKEN}}' https://api.example.com/me\n\n")
	fmt.Fprintf(&b, "  # Pipe the body into jq, keep the diagnostics out of the way\n")
	fmt.Fprintf(&b, "  ilo-pana -s https://api.example.com/users | jq '.[0].name'\n\n")
	fmt.Fprintf(&b, "  # Save the body to a file, with response headers on stdout\n")
	fmt.Fprintf(&b, "  ilo-pana -i -o out.json https://api.example.com/users\n")
	_, _ = io.WriteString(output, b.String()) // usage text is best effort
}

// parseHeaders converts a slice of header strings into a map. Header names
// are case-insensitive: when a name repeats (even with different case), the
// last value wins, under the spelling of the last occurrence, and a warning
// is printed.
func parseHeaders(headerStrings []string, stderr io.Writer) (map[string]string, error) {
	headers := make(map[string]string)
	spelling := make(map[string]string) // lowercase name -> key used in headers

	for _, headerString := range headerStrings {
		colonIndex := strings.Index(headerString, ":")
		if colonIndex == -1 {
			return nil, fmt.Errorf("invalid header format %q, expected 'Key: Value'", headerString)
		}

		key := strings.TrimSpace(headerString[:colonIndex])
		value := strings.TrimSpace(headerString[colonIndex+1:])

		if key == "" {
			return nil, fmt.Errorf("empty header key in %q", headerString)
		}

		lower := strings.ToLower(key)
		if previous, exists := spelling[lower]; exists {
			diagf(stderr, "Warning: Duplicate header %q, using latest value\n", key)
			delete(headers, previous)
		}
		spelling[lower] = key
		headers[key] = value
	}

	return headers, nil
}
