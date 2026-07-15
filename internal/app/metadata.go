package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const maxMetadataHTMLSize = 1 << 20

type SiteMetadata struct {
	Title   string
	IconURL string
}

var siteMetadataClient = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("站点跳转次数过多")
		}
		if !isSafeHTTPURL(req.URL) {
			return errors.New("站点跳转地址无效")
		}
		return nil
	},
}

func FetchSiteMetadata(ctx context.Context, pageURL string) (SiteMetadata, error) {
	normalized, err := NormalizeURL(pageURL)
	if err != nil {
		return SiteMetadata{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized, nil)
	if err != nil {
		return SiteMetadata{}, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("User-Agent", "Admin-Dock/1.0")

	response, err := siteMetadataClient.Do(req)
	if err != nil {
		return SiteMetadata{}, fmt.Errorf("读取站点页面失败: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return SiteMetadata{}, fmt.Errorf("站点返回状态码 %d", response.StatusCode)
	}
	contentType := response.Header.Get("Content-Type")
	if err := validateHTMLContentType(contentType); err != nil {
		return SiteMetadata{}, err
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxMetadataHTMLSize+1))
	if err != nil {
		return SiteMetadata{}, fmt.Errorf("读取站点页面失败: %w", err)
	}
	if len(body) > maxMetadataHTMLSize {
		return SiteMetadata{}, errors.New("站点页面超过 1 MB")
	}

	reader, err := charset.NewReader(bytes.NewReader(body), contentType)
	if err != nil {
		return SiteMetadata{}, fmt.Errorf("识别站点页面编码失败: %w", err)
	}
	document, err := html.Parse(reader)
	if err != nil {
		return SiteMetadata{}, fmt.Errorf("解析站点页面失败: %w", err)
	}
	return parseSiteMetadata(document, response.Request.URL), nil
}

func validateHTMLContentType(contentType string) error {
	if strings.TrimSpace(contentType) == "" {
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return errors.New("站点页面类型无效")
	}
	if mediaType != "text/html" && mediaType != "application/xhtml+xml" {
		return errors.New("站点返回的不是 HTML 页面")
	}
	return nil
}

func parseSiteMetadata(document *html.Node, pageURL *url.URL) SiteMetadata {
	metadata := SiteMetadata{}
	baseURL := pageURL

	walkHTML(document, func(node *html.Node) {
		if node.Type != html.ElementNode {
			return
		}
		switch strings.ToLower(node.Data) {
		case "title":
			if metadata.Title == "" {
				metadata.Title = normalizeTitle(textContent(node))
			}
		case "base":
			if href := htmlAttribute(node, "href"); href != "" && baseURL == pageURL {
				if resolved := resolveHTTPURL(pageURL, href); resolved != "" {
					baseURL, _ = url.Parse(resolved)
				}
			}
		}
	})

	iconScore := 0
	walkHTML(document, func(node *html.Node) {
		if node.Type != html.ElementNode || !strings.EqualFold(node.Data, "link") {
			return
		}
		score := iconRelScore(htmlAttribute(node, "rel"))
		resolved := resolveHTTPURL(baseURL, htmlAttribute(node, "href"))
		if score > iconScore && resolved != "" {
			iconScore = score
			metadata.IconURL = resolved
		}
	})
	return metadata
}

func walkHTML(node *html.Node, visit func(*html.Node)) {
	visit(node)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		walkHTML(child, visit)
	}
}

func textContent(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.TextNode {
			builder.WriteString(current.Data)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return builder.String()
}

func normalizeTitle(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > 120 {
		value = string(runes[:120])
	}
	return value
}

func htmlAttribute(node *html.Node, name string) string {
	for _, attribute := range node.Attr {
		if strings.EqualFold(attribute.Key, name) {
			return strings.TrimSpace(attribute.Val)
		}
	}
	return ""
}

func iconRelScore(value string) int {
	hasIcon := false
	hasAppleTouchIcon := false
	for _, token := range strings.Fields(strings.ToLower(value)) {
		switch token {
		case "icon":
			hasIcon = true
		case "apple-touch-icon", "apple-touch-icon-precomposed":
			hasAppleTouchIcon = true
		}
	}
	if hasIcon {
		return 2
	}
	if hasAppleTouchIcon {
		return 1
	}
	return 0
}

func resolveHTTPURL(base *url.URL, reference string) string {
	parsed, err := url.Parse(strings.TrimSpace(reference))
	if err != nil {
		return ""
	}
	resolved := base.ResolveReference(parsed)
	if !isSafeHTTPURL(resolved) {
		return ""
	}
	resolved.Fragment = ""
	return resolved.String()
}

func isSafeHTTPURL(parsed *url.URL) bool {
	return parsed != nil && parsed.Hostname() != "" && parsed.User == nil &&
		(parsed.Scheme == "http" || parsed.Scheme == "https")
}
