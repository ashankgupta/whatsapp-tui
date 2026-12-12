package tui

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"whatsapp-tui/history"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"golang.org/x/net/html"
	"google.golang.org/protobuf/proto"
)

// Link previews. When a sent message contains a link, the page's title and
// description are fetched (4 s at most, HTML only, the first 512 KB) and
// sent with the message, so the phone shows a preview card like WhatsApp's
// own. Received previews are stored from the message. Bubbles show the
// title under the text. WHATSAPP_TUI_LINK_PREVIEWS=off turns fetching off.

const (
	previewTimeout  = 4 * time.Second
	previewMaxBytes = 512 << 10
	previewEnv      = "WHATSAPP_TUI_LINK_PREVIEWS"
)

var linkPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

type linkPreview struct {
	url, matched, pageTitle, description string
}

// previewHTTP is replaced in tests.
var previewHTTP = &http.Client{
	Timeout: previewTimeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// firstLink returns the first http(s) link in text, without trailing
// punctuation that usually ends the sentence rather than the link.
func firstLink(text string) string {
	link := linkPattern.FindString(text)
	link = strings.TrimRight(link, ".,;:!?)]}*_~")
	if _, err := url.Parse(link); err != nil {
		return ""
	}
	return link
}

// linkPreviewFor fetches a preview for the first link in text, or returns
// nil (no link, turned off, not HTML, no title, or too slow).
func linkPreviewFor(ctx context.Context, text string) *linkPreview {
	if strings.EqualFold(os.Getenv(previewEnv), "off") {
		return nil
	}
	link := firstLink(text)
	if link == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, previewTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil
	}
	// A browser-like Accept gets the HTML page; the agent names no one.
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; whatsapp-tui link preview)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := previewHTTP.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		return nil
	}
	title, desc := parsePreview(io.LimitReader(resp.Body, previewMaxBytes))
	if title == "" {
		return nil
	}
	return &linkPreview{url: resp.Request.URL.String(), matched: link, pageTitle: title, description: desc}
}

// parsePreview reads og:title/og:description, falling back to <title> and
// the description meta tag. It stops at </head>.
func parsePreview(r io.Reader) (title, desc string) {
	var plainTitle, plainDesc string
	z := html.NewTokenizer(r)
	inTitle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return pickPreview(title, plainTitle), pickPreview(desc, plainDesc)
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			switch t.Data {
			case "title":
				inTitle = plainTitle == ""
			case "meta":
				var key, content string
				for _, a := range t.Attr {
					switch strings.ToLower(a.Key) {
					case "property", "name":
						key = strings.ToLower(a.Val)
					case "content":
						content = a.Val
					}
				}
				switch key {
				case "og:title":
					title = content
				case "og:description":
					desc = content
				case "twitter:title":
					if title == "" {
						title = content
					}
				case "description":
					plainDesc = content
				}
			case "body":
				return pickPreview(title, plainTitle), pickPreview(desc, plainDesc)
			}
		case html.TextToken:
			if inTitle {
				plainTitle += string(z.Text())
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "title":
				inTitle = false
			case "head":
				return pickPreview(title, plainTitle), pickPreview(desc, plainDesc)
			}
		}
	}
}

func pickPreview(preferred, fallback string) string {
	s := preferred
	if strings.TrimSpace(s) == "" {
		s = fallback
	}
	s = strings.Join(strings.Fields(html.UnescapeString(s)), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:199]) + "…"
	}
	return s
}

// apply adds the preview to an outgoing text message. nil does nothing.
func (p *linkPreview) apply(ext *waE2E.ExtendedTextMessage) {
	if p == nil {
		return
	}
	ext.MatchedText = proto.String(p.matched)
	ext.Title = proto.String(p.pageTitle)
	if p.description != "" {
		ext.Description = proto.String(p.description)
	}
	ext.PreviewType = waE2E.ExtendedTextMessage_NONE.Enum()
}

func (p *linkPreview) title() string {
	if p == nil {
		return ""
	}
	return p.pageTitle
}

func (p *linkPreview) link() string {
	if p == nil {
		return ""
	}
	return p.matched
}

// withPreview adds the link preview's title and site under the text.
func (m Model) withPreview(msg history.Message, content string) string {
	if msg.PreviewTitle == "" {
		return content
	}
	_, maxStyleWidth := m.bubbleWidths()
	width := max(4, maxStyleWidth-6)
	site := msg.PreviewURL
	if u, err := url.Parse(msg.PreviewURL); err == nil && u.Host != "" {
		site = strings.TrimPrefix(u.Host, "www.")
	}
	bar, titleStyle, siteStyle := mutedStyle, accentBoldStyle, secondaryStyle
	if msg.FromMe {
		bar, titleStyle, siteStyle = bubbleTimeSentStyle, quoteAuthorSentStyle, bubbleTimeSentStyle
	}
	lines := []string{bar.Render("▎ ") + titleStyle.Render(truncate(msg.PreviewTitle, width-2))}
	if site != "" {
		lines = append(lines, bar.Render("▎ ")+siteStyle.Render(truncate(site, width-2)))
	}
	return content + "\n" + strings.Join(lines, "\n")
}
