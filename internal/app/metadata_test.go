package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFetchSiteMetadataExtractsTitleAndPreferredIcon(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><head>
			<base href="/static/">
			<title>  Grafana &amp; Metrics
			 Dashboard  </title>
			<link rel="apple-touch-icon" href="apple.png">
			<link rel="icon" href="icons/site.svg">
		</head></html>`)
	}))
	defer server.Close()

	metadata, err := FetchSiteMetadata(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Title != "Grafana & Metrics Dashboard" {
		t.Fatalf("title = %q", metadata.Title)
	}
	if metadata.IconURL != server.URL+"/static/icons/site.svg" {
		t.Fatalf("icon URL = %q", metadata.IconURL)
	}
}

func TestFetchSiteMetadataResolvesProtocolRelativeIcon(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		host := strings.TrimPrefix(server.URL, "http://")
		fmt.Fprintf(w, `<title>Console</title><link rel="shortcut icon" href="//%s/icon.png">`, host)
	}))
	defer server.Close()

	metadata, err := FetchSiteMetadata(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.IconURL != server.URL+"/icon.png" {
		t.Fatalf("icon URL = %q", metadata.IconURL)
	}
}

func TestFetchSiteMetadataUsesFinalRedirectURLAsBase(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/nested/page", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<title>Redirected</title><link rel="icon" href="icon.png">`)
	}))
	defer server.Close()

	metadata, err := FetchSiteMetadata(context.Background(), server.URL+"/start")
	if err != nil {
		t.Fatal(err)
	}
	if metadata.IconURL != server.URL+"/nested/icon.png" {
		t.Fatalf("icon URL = %q", metadata.IconURL)
	}
}

func TestFetchSiteMetadataIgnoresUnsupportedIconSchemes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<title>Safe</title><link rel="icon" href="javascript:alert(1)">`)
	}))
	defer server.Close()

	metadata, err := FetchSiteMetadata(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.IconURL != "" {
		t.Fatalf("icon URL = %q, want empty", metadata.IconURL)
	}
}

func TestFetchSiteMetadataSkipsInvalidIconCandidate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<title>Safe</title>
			<link rel="icon" href="javascript:alert(1)">
			<link rel="icon" href="/valid.svg">`)
	}))
	defer server.Close()

	metadata, err := FetchSiteMetadata(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.IconURL != server.URL+"/valid.svg" {
		t.Fatalf("icon URL = %q", metadata.IconURL)
	}
}

func TestFetchSiteMetadataRejectsUnsupportedContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"title":"not html"}`)
	}))
	defer server.Close()

	if _, err := FetchSiteMetadata(context.Background(), server.URL); err == nil {
		t.Fatal("expected unsupported content type error")
	}
}

func TestFetchSiteMetadataLimitsHTMLSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, strings.Repeat("x", maxMetadataHTMLSize+1))
	}))
	defer server.Close()

	if _, err := FetchSiteMetadata(context.Background(), server.URL); err == nil {
		t.Fatal("expected oversized HTML error")
	}
}

func TestFetchSiteMetadataRejectsTooManyRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
		http.Redirect(w, r, fmt.Sprintf("/%d", count+1), http.StatusFound)
	}))
	defer server.Close()

	if _, err := FetchSiteMetadata(context.Background(), server.URL+"/0"); err == nil {
		t.Fatal("expected redirect limit error")
	}
}

func TestFetchSiteMetadataTimesOutWithContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
			fmt.Fprint(w, "<title>Too late</title>")
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := FetchSiteMetadata(ctx, server.URL); err == nil {
		t.Fatal("expected timeout error")
	}
	if elapsed := time.Since(started); elapsed > 500*time.Millisecond {
		t.Fatalf("request took %s", elapsed)
	}
}
