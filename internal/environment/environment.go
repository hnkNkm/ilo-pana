// Package environment provides named variable sets ("environments")
// for the GUI, e.g. dev/staging/prod. An environment is a persisted
// set of key-value variables that are merged into {{VAR}} expansion
// when a request is sent.
package environment

import "time"

// Environment is a named set of variables.
type Environment struct {
	Name      string            `json:"name"`
	Variables map[string]string `json:"variables"`
	Created   time.Time         `json:"created"`
	Updated   time.Time         `json:"updated"`
}
