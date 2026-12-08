package client

import "ilo-pana/internal/response"

// ResponseData converts the response part of a Result into the structure the
// GUI receives: headers with duplicates in received order, the raw body (or
// base64 for binary content) and the final URL, nothing masked or
// reformatted.
func (r *Result) ResponseData() *response.ResponseData {
	headers := make([]response.Header, len(r.Headers))
	for i, h := range r.Headers {
		headers[i] = response.Header{Name: h.Name, Value: h.Value}
	}
	return response.Build(response.Parts{
		StatusCode:  r.StatusCode,
		Status:      r.Status,
		Proto:       r.Proto,
		URL:         r.URL,
		Headers:     headers,
		ContentType: r.ContentType,
		Body:        r.Body,
		Truncated:   r.Truncated,
		Elapsed:     r.Elapsed,
	})
}
