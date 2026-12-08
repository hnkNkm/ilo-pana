package client

import (
	"io"
	"net/http"
)

// reply writes a handler's response body. A write error only means that the
// client went away, which these tests do not care about.
func reply(w http.ResponseWriter, body string) {
	_, _ = io.WriteString(w, body)
}
