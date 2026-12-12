package tui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
)

func TestFirstLink(t *testing.T) {
	for in, want := range map[string]string{
		"see https://go.dev/doc.":     "https://go.dev/doc",
		"(https://example.com/a?b=1)": "https://example.com/a?b=1",
		"no link here":                "",
		"http://x.io/path, and more":  "http://x.io/path",
	} {
		if got := firstLink(in); got != want {
			t.Errorf("firstLink(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParsePreview(t *testing.T) {
	page := `<html><head><title> Plain &amp; simple </title>
<meta name="description" content="fallback">
<meta property="og:title" content="The  Go
 Programming Language">
<meta property="og:description" content="Go is &quot;fast&quot;">
</head><body>ignored <title>no</title></body></html>`
	title, desc := parsePreview(strings.NewReader(page))
	if title != "The Go Programming Language" || desc != `Go is "fast"` {
		t.Errorf("og: %q / %q", title, desc)
	}
	title, desc = parsePreview(strings.NewReader(`<title>Plain &amp; simple</title><meta name=description content=fallback>`))
	if title != "Plain & simple" || desc != "fallback" {
		t.Errorf("fallback: %q / %q", title, desc)
	}
}

func TestLinkPreviewFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<head><meta property="og:title" content="Hello page"></head>`))
		case "/file":
			w.Header().Set("Content-Type", "application/pdf")
			w.Write([]byte("%PDF"))
		}
	}))
	defer srv.Close()
	defer srv.Client().CloseIdleConnections()

	p := linkPreviewFor(context.Background(), "look "+srv.URL+"/page!")
	if p.title() != "Hello page" || p.link() != srv.URL+"/page" {
		t.Fatalf("preview = %+v", p)
	}
	ext := &waE2E.ExtendedTextMessage{}
	p.apply(ext)
	if ext.GetTitle() != "Hello page" || ext.GetMatchedText() != srv.URL+"/page" {
		t.Errorf("apply: %v", ext)
	}
	if linkPreviewFor(context.Background(), srv.URL+"/file") != nil {
		t.Error("a PDF got a preview")
	}
	t.Setenv(previewEnv, "off")
	if linkPreviewFor(context.Background(), srv.URL+"/page") != nil {
		t.Error("previews were not turned off")
	}
	var none *linkPreview
	none.apply(ext) // nil-safe
	if none.title() != "" || none.link() != "" {
		t.Error("nil preview has values")
	}
}

func TestPreviewShowsInBubble(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	i := len(m.chatMessages) - 1
	m.chatMessages[i].PreviewTitle = "The Go Programming Language"
	m.chatMessages[i].PreviewURL = "https://www.go.dev/doc"
	m.chatScroll = m.maxChatScroll()
	view := m.View()
	if !strings.Contains(view, "The Go Programming Language") || !strings.Contains(view, "go.dev") {
		t.Error("preview card not drawn")
	}
	if got := len(strings.Split(view, "\n")); got != 30 {
		t.Errorf("view has %d lines", got)
	}
}
