// Package variables handles variable expansion for templates
package variables

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// pattern matches {{variable_name}} with optional spaces.
var pattern = regexp.MustCompile(`\{\{\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\}\}`)

// Expander handles variable expansion with multiple sources
type Expander struct {
	variables map[string]string
	useEnv    bool
}

// New creates a variable expander that falls back to the process
// environment for names it does not know (CLI behavior). An environment
// variable that is set but empty counts as defined.
func New() *Expander {
	return &Expander{
		variables: make(map[string]string),
		useEnv:    true,
	}
}

// NewIsolated creates a variable expander that only knows the variables set
// on it and never reads the process environment. Use it for untrusted
// templates (GUI collections, imported specs), where a {{NAME}} must not be
// able to pull a secret such as an AWS key from the environment.
func NewIsolated() *Expander {
	return &Expander{variables: make(map[string]string)}
}

// Set adds or updates a variable
func (e *Expander) Set(key, value string) {
	e.variables[key] = value
}

// SetAll adds multiple variables at once
func (e *Expander) SetAll(vars map[string]string) {
	for k, v := range vars {
		e.variables[k] = v
	}
}

// Get retrieves a variable value with fallback to environment
func (e *Expander) Get(key string) (string, bool) {
	// First check internal variables
	if val, ok := e.variables[key]; ok {
		return val, true
	}

	// Then check environment variables if enabled
	if e.useEnv {
		return os.LookupEnv(key)
	}

	return "", false
}

// Expand replaces all {{variable}} patterns in the input string. Undefined
// variables pass through unchanged.
func (e *Expander) Expand(input string) string {
	return e.ExpandReport(input, nil)
}

// ExpandReport is Expand that calls report with the name of every undefined
// variable it leaves in place (once per occurrence). report may be nil.
func (e *Expander) ExpandReport(input string, report func(name string)) string {
	return pattern.ReplaceAllStringFunc(input, func(match string) string {
		varName := pattern.FindStringSubmatch(match)[1]
		if value, ok := e.Get(varName); ok {
			return value
		}
		if report != nil {
			report(varName)
		}
		return match
	})
}

// ExpandWithWarnings expands variables and collects warnings for undefined variables
func (e *Expander) ExpandWithWarnings(input string) (string, []string) {
	var warnings []string
	result := e.ExpandReport(input, func(name string) {
		warnings = append(warnings, "undefined variable: "+name)
	})
	return result, warnings
}

// ExpandHeaders expands variables in header values
func (e *Expander) ExpandHeaders(headers map[string]string) map[string]string {
	return e.ExpandHeadersReport(headers, nil)
}

// ExpandHeadersReport is ExpandHeaders that reports undefined variables like
// ExpandReport. Headers are visited in sorted key order so the report order
// is deterministic.
func (e *Expander) ExpandHeadersReport(headers map[string]string, report func(name string)) map[string]string {
	expanded := make(map[string]string, len(headers))
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		expanded[key] = e.ExpandReport(headers[key], report)
	}
	return expanded
}

// UndefinedSet collects undefined variable names across several expansions,
// without duplicates.
type UndefinedSet struct {
	seen  map[string]bool
	names []string
}

// Add records a name (usable as the report callback of the Expand*Report
// methods).
func (u *UndefinedSet) Add(name string) {
	if u.seen == nil {
		u.seen = make(map[string]bool)
	}
	if !u.seen[name] {
		u.seen[name] = true
		u.names = append(u.names, name)
	}
}

// Names returns the collected names in first-seen order.
func (u *UndefinedSet) Names() []string {
	return u.names
}

// Warning formats the collected names as "undefined variables: A, B", or ""
// when none were collected.
func (u *UndefinedSet) Warning() string {
	if len(u.names) == 0 {
		return ""
	}
	return "undefined variables: " + strings.Join(u.names, ", ")
}

// ParseVariables parses key=value pairs from command line arguments
func ParseVariables(args []string) (map[string]string, error) {
	vars := make(map[string]string)

	for _, arg := range args {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid variable format %q, expected 'key=value'", arg)
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		if key == "" {
			return nil, fmt.Errorf("empty variable key in %q", arg)
		}

		// Validate variable name
		if !isValidVariableName(key) {
			return nil, fmt.Errorf("invalid variable name %q: must start with letter or underscore and contain only letters, numbers, and underscores", key)
		}

		vars[key] = value
	}

	return vars, nil
}

// isValidVariableName checks if a variable name is valid
func isValidVariableName(name string) bool {
	if len(name) == 0 {
		return false
	}

	// Must start with letter or underscore
	first := name[0]
	if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || first == '_') {
		return false
	}

	// Rest must be letters, numbers, or underscores
	for i := 1; i < len(name); i++ {
		ch := name[i]
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_') {
			return false
		}
	}

	return true
}
