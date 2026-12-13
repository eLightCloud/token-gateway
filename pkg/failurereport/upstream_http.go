package failurereport

import (
	"io"
	"net/http"
	"strings"
)

const (
	UpstreamRequest  = "upstream_request"
	UpstreamResponse = "upstream_response"
)

// DoUpstream observes the serialized payloads as the transport and the relay
// read them. Never hold the capture across network I/O or read ahead of either.
func (c *Capture) DoUpstream(req *http.Request, send func(*http.Request) (*http.Response, error)) (*http.Response, error) {
	if !c.tryObserve() {
		return send(req)
	}
	out := c.part(UpstreamRequest)
	in := c.part(UpstreamResponse)
	out.Attempt, out.Channel = c.attempt, c.channel
	in.Attempt, in.Channel = c.attempt, c.channel
	in.Status = "not_received"
	// Keep the caller's request and its replay source intact. A transport
	// retry of the same body must not concatenate copies in the archive.
	req = req.WithContext(req.Context())
	req.Body = out.observeBody(req.Body, req.Header.Get("Content-Type"))
	c.endObservation()

	resp, err := send(req)
	if resp != nil && c.tryObserve() {
		in.HTTPStatus = resp.StatusCode
		// Protocol upgrades hand a bidirectional connection to the caller.
		if resp.StatusCode == http.StatusSwitchingProtocols {
			in.Status = "media_skipped"
		} else {
			resp.Body = in.observeBody(resp.Body, resp.Header.Get("Content-Type"))
		}
		c.endObservation()
	}
	return resp, err
}

func (p *Part) observeBody(body io.ReadCloser, contentType string) io.ReadCloser {
	if body == nil || body == http.NoBody {
		p.Status = "no_body"
		return body
	}
	if p.owner == nil {
		return body
	}
	p.Status = "not_read"
	return observedBody{
		ReadCloser:  body,
		part:        p,
		contentType: contentType,
		stream:      strings.HasPrefix(strings.ToLower(contentType), "text/event-stream"),
	}
}
