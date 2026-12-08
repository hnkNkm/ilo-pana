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
	sent := response.SentRequest{
		Method:   r.Request.Method,
		URL:      r.Request.URL,
		BodySize: r.Request.BodySize,
		Headers:  make([]response.Header, len(r.Request.Headers)),
	}
	for i, h := range r.Request.Headers {
		sent.Headers[i] = response.Header{Name: h.Name, Value: h.Value}
	}
	sent.Body, sent.BodyIsBinary = response.BodyText(r.Request.Body, r.Request.BodySize > int64(len(r.Request.Body)))

	hops := make([]response.Hop, len(r.Redirects))
	for i, h := range r.Redirects {
		hops[i] = response.Hop{Method: h.Method, URL: h.URL, StatusCode: h.StatusCode}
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
		Timing: response.Timing{
			DNSMs:       response.Millis(r.Timing.DNS),
			ConnectMs:   response.Millis(r.Timing.Connect),
			TLSMs:       response.Millis(r.Timing.TLS),
			FirstByteMs: response.Millis(r.Timing.FirstByte),
			DownloadMs:  response.Millis(r.Timing.Download),
			TotalMs:     response.Millis(r.Timing.Total),
		},
		Request:   sent,
		Redirects: hops,
	})
}
