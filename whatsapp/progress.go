package whatsapp

import (
	"context"
	"io"
	"net/http"

	"go.mau.fi/whatsmeow"
)

// Transfer progress for media uploads and downloads. whatsmeow has no
// progress callback, but every media request goes through its media HTTP
// client with the caller's context. progressTransport counts the bytes of
// requests whose context carries a ProgressFunc: the request body for
// uploads, the response body for downloads.

// ProgressFunc receives bytes moved so far and the total (0 when the server
// did not say). It is called from the transfer goroutine, often; keep it
// cheap and thread-safe.
type ProgressFunc func(done, total int64)

type progressKey struct{}

// WithProgress attaches fn to ctx so media requests made with it report
// progress.
func WithProgress(ctx context.Context, fn ProgressFunc) context.Context {
	return context.WithValue(ctx, progressKey{}, fn)
}

func progressFrom(ctx context.Context) ProgressFunc {
	fn, _ := ctx.Value(progressKey{}).(ProgressFunc)
	return fn
}

// EnableProgress gives client a media HTTP client that reports progress.
// It matches whatsmeow's default (a clone of http.DefaultTransport), so
// call it before any SetProxy.
func EnableProgress(client *whatsmeow.Client) {
	client.SetMediaHTTPClient(NewProgressHTTPClient())
}

// NewProgressHTTPClient is an HTTP client whose requests report progress
// when their context carries a ProgressFunc.
func NewProgressHTTPClient() *http.Client {
	return &http.Client{
		Transport: progressTransport{base: http.DefaultTransport.(*http.Transport).Clone()},
	}
}

type progressTransport struct {
	base http.RoundTripper
}

func (t progressTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	fn := progressFrom(req.Context())
	if fn == nil {
		return t.base.RoundTrip(req)
	}
	if req.Body != nil && req.Body != http.NoBody && req.ContentLength > 0 {
		// Upload: count what the transport reads from the body. A
		// RoundTripper must not change the caller's request, so use a copy.
		sent := req.Clone(req.Context())
		sent.Body = &countingReader{r: req.Body, total: req.ContentLength, fn: fn}
		if req.GetBody != nil {
			sent.GetBody = func() (io.ReadCloser, error) {
				body, err := req.GetBody()
				if err != nil {
					return nil, err
				}
				return &countingReader{r: body, total: req.ContentLength, fn: fn}, nil
			}
		}
		fn(0, req.ContentLength)
		return t.base.RoundTrip(sent)
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusOK || resp.Body == nil {
		return resp, err
	}
	total := max(resp.ContentLength, 0)
	fn(0, total)
	resp.Body = &countingReader{r: resp.Body, total: total, fn: fn}
	return resp, nil
}

// countingReader reports every read to fn.
type countingReader struct {
	r     io.ReadCloser
	done  int64
	total int64
	fn    ProgressFunc
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.done += int64(n)
		c.fn(c.done, c.total)
	}
	return n, err
}

func (c *countingReader) Close() error { return c.r.Close() }
