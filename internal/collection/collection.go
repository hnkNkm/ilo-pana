// Package collection provides named request storage for the GUI.
// A Collection is a group of SavedRequests persisted as a JSON file,
// so it can be versioned with Git like Postman/Bruno collections.
package collection

import (
	"encoding/json"
	"fmt"
	"time"

	"ilo-pana/internal/capture"
)

// SavedRequest is a named, reusable request. It stores the full editor state
// except secrets (auth passwords/tokens) and file contents. Every field added
// after the first release is optional, so older files keep loading.
type SavedRequest struct {
	Name      string            `json:"name"`
	Method    string            `json:"method"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers,omitempty"`
	Body      string            `json:"body,omitempty"`
	Variables map[string]string `json:"variables,omitempty"`
	// DisabledHeaders and DisabledVariables are rows the user switched off in
	// the editor. They are only stored so that "Save request" does not lose
	// them; they are never sent and never expanded.
	DisabledHeaders   map[string]string `json:"disabledHeaders,omitempty"`
	DisabledVariables map[string]string `json:"disabledVariables,omitempty"`

	// BodyFormat is "multipart" or "urlencoded" (empty = raw Body).
	BodyFormat string `json:"bodyFormat,omitempty"`
	// FormFields hold the form body for BodyFormat multipart/urlencoded.
	FormFields []SavedFormField `json:"formFields,omitempty"`
	// TimeoutSec is the request timeout in seconds (0 = default).
	TimeoutSec  int    `json:"timeoutSec,omitempty"`
	SessionName string `json:"sessionName,omitempty"`
	// Environment is the name of the environment the request was saved with.
	Environment string           `json:"environment,omitempty"`
	Assertions  []SavedAssertion `json:"assertions,omitempty"`
	// Auth records the auth type and username; the secret is never stored.
	Auth *SavedAuth `json:"auth,omitempty"`

	// Captures take values from the response into variables (request chaining).
	Captures []capture.Rule `json:"captures,omitempty"`

	// Insecure skips TLS certificate verification when the request is sent.
	Insecure bool `json:"insecure,omitempty"`
	// NoFollow returns the first redirect response instead of following it.
	NoFollow bool `json:"noFollow,omitempty"`
	// MaxRedirects is the redirect limit (0 = default).
	MaxRedirects int `json:"maxRedirects,omitempty"`

	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// SavedFormField is a form body entry. File parts keep their file name and
// content type but never their content: the file must be attached again.
type SavedFormField struct {
	Key         string `json:"key"`
	Value       string `json:"value,omitempty"`
	Type        string `json:"type,omitempty"` // "text" (default) or "file"
	FileName    string `json:"fileName,omitempty"`
	ContentType string `json:"contentType,omitempty"`
}

// SavedAssertion is a response assertion rule saved with a request.
type SavedAssertion struct {
	Name     string `json:"name,omitempty"`
	Kind     string `json:"kind"`
	Target   string `json:"target,omitempty"`
	Expected string `json:"expected,omitempty"`
}

// SavedAuth is the non-secret part of the Auth tab.
type SavedAuth struct {
	Type     string `json:"type"` // "basic" or "bearer"
	Username string `json:"username,omitempty"`
}

// Collection is a named group of saved requests.
type Collection struct {
	Name     string         `json:"name"`
	Requests []SavedRequest `json:"requests"`
	Created  time.Time      `json:"created"`
	Updated  time.Time      `json:"updated"`
}

// Upsert adds or replaces a request with the same name.
func (c *Collection) Upsert(req SavedRequest) {
	for i, existing := range c.Requests {
		if existing.Name == req.Name {
			req.Created = existing.Created
			c.Requests[i] = req
			return
		}
	}
	c.Requests = append(c.Requests, req)
}

// Find returns a request by name and whether it exists.
func (c *Collection) Find(name string) (SavedRequest, bool) {
	for _, existing := range c.Requests {
		if existing.Name == name {
			return existing, true
		}
	}
	return SavedRequest{}, false
}

// Remove deletes a request by name. Returns true if it was found.
func (c *Collection) Remove(name string) bool {
	for i, existing := range c.Requests {
		if existing.Name == name {
			c.Requests = append(c.Requests[:i], c.Requests[i+1:]...)
			return true
		}
	}
	return false
}

// ToJSON serializes the collection to indented JSON.
func (c *Collection) ToJSON() (string, error) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to encode collection: %w", err)
	}
	return string(data), nil
}

// UnmarshalJSON parses a collection from a JSON string.
func UnmarshalJSON(data string) (*Collection, error) {
	var c Collection
	if err := json.Unmarshal([]byte(data), &c); err != nil {
		return nil, fmt.Errorf("invalid collection JSON: %w", err)
	}
	return &c, nil
}
