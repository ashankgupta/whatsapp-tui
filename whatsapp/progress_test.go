package whatsapp

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
)

type progressLog struct {
	mu    sync.Mutex
	calls [][2]int64
}

func (l *progressLog) fn(done, total int64) {
	l.mu.Lock()
	l.calls = append(l.calls, [2]int64{done, total})
	l.mu.Unlock()
}

func (l *progressLog) last() [2]int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.calls) == 0 {
		return [2]int64{-1, -1}
	}
	return l.calls[len(l.calls)-1]
}

const payloadSize = 3<<20 + 123

func TestProgressCountsUploadsAndDownloads(t *testing.T) {
	payload := bytes.Repeat([]byte("x"), payloadSize)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			n, _ := io.Copy(io.Discard, r.Body)
			w.Write([]byte(`{"size":` + strconv.FormatInt(n, 10) + `}`))
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		w.Write(payload)
	}))
	defer srv.Close()
	client := NewProgressHTTPClient()
	defer client.CloseIdleConnections()

	// Upload: the request body is counted against Content-Length.
	var up progressLog
	ctx := WithProgress(context.Background(), up.fn)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL, bytes.NewReader(payload))
	original := req.Body
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if got := up.last(); got != [2]int64{payloadSize, payloadSize} {
		t.Errorf("upload last progress = %v", got)
	}
	if req.Body != original {
		t.Error("the caller's request was modified")
	}
	if len(up.calls) < 3 {
		t.Errorf("upload reported only %d times", len(up.calls))
	}

	// Download: the response body is counted against Content-Length.
	var down progressLog
	req, _ = http.NewRequestWithContext(WithProgress(context.Background(), down.fn), http.MethodGet, srv.URL, nil)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if len(data) != payloadSize {
		t.Fatalf("downloaded %d bytes", len(data))
	}
	if got := down.last(); got != [2]int64{payloadSize, payloadSize} {
		t.Errorf("download last progress = %v", got)
	}
	for i := 1; i < len(down.calls); i++ {
		if down.calls[i][0] < down.calls[i-1][0] {
			t.Fatalf("progress went backwards: %v then %v", down.calls[i-1], down.calls[i])
		}
	}

	// Without a reporter nothing is wrapped.
	req, _ = http.NewRequest(http.MethodGet, srv.URL, nil)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, wrapped := resp.Body.(*countingReader); wrapped {
		t.Error("response wrapped without a progress reporter")
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}
