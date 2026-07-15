package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBookmarkLifecycle(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	server := httptest.NewServer(NewHandler(store, ""))
	defer server.Close()

	response := request(t, server.Client(), http.MethodGet, server.URL+"/api/bookmarks", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d", response.StatusCode)
	}
	var list struct {
		Bookmarks []Bookmark `json:"bookmarks"`
	}
	decodeResponse(t, response, &list)
	if len(list.Bookmarks) != 0 {
		t.Fatalf("expected empty list, got %d bookmarks", len(list.Bookmarks))
	}

	icon := base64.StdEncoding.EncodeToString([]byte("fake-png"))
	create := map[string]any{
		"url":         "grafana.example.com",
		"title":       "Grafana",
		"environment": "prod",
		"iconData":    icon,
		"iconMime":    "image/png",
	}
	response = request(t, server.Client(), http.MethodPost, server.URL+"/api/bookmarks", create)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d: %s", response.StatusCode, readBody(t, response))
	}
	var created Bookmark
	decodeResponse(t, response, &created)
	if created.URL != "https://grafana.example.com" || !created.HasCustomIcon {
		t.Fatalf("unexpected created bookmark: %#v", created)
	}

	response = request(t, server.Client(), http.MethodGet, server.URL+"/api/bookmarks/"+idString(created.ID)+"/icon", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("icon status = %d", response.StatusCode)
	}
	iconBody, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if string(iconBody) != "fake-png" {
		t.Fatalf("unexpected icon body %q", string(iconBody))
	}

	update := map[string]any{
		"url":             "https://grafana.example.com/monitoring",
		"title":           "Grafana Monitoring",
		"environment":     "test",
		"clearCustomIcon": true,
	}
	response = request(t, server.Client(), http.MethodPut, server.URL+"/api/bookmarks/"+idString(created.ID), update)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d: %s", response.StatusCode, readBody(t, response))
	}
	var updated Bookmark
	decodeResponse(t, response, &updated)
	if updated.Environment != "test" || updated.HasCustomIcon {
		t.Fatalf("unexpected updated bookmark: %#v", updated)
	}

	response = request(t, server.Client(), http.MethodDelete, server.URL+"/api/bookmarks/"+idString(created.ID), nil)
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", response.StatusCode)
	}
	response.Body.Close()

	response = request(t, server.Client(), http.MethodGet, server.URL+"/api/bookmarks", nil)
	decodeResponse(t, response, &list)
	if len(list.Bookmarks) != 0 {
		t.Fatalf("expected empty list after delete, got %d", len(list.Bookmarks))
	}
}

func TestValidationAndConflicts(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := httptest.NewServer(NewHandler(store, ""))
	defer server.Close()

	invalid := map[string]any{"url": "javascript:alert(1)", "title": "Bad", "environment": "prod"}
	response := request(t, server.Client(), http.MethodPost, server.URL+"/api/bookmarks", invalid)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid status = %d", response.StatusCode)
	}
	response.Body.Close()

	valid := map[string]any{"url": "https://example.com", "title": "Example", "environment": "dev"}
	response = request(t, server.Client(), http.MethodPost, server.URL+"/api/bookmarks", valid)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("first create status = %d", response.StatusCode)
	}
	response.Body.Close()
	response = request(t, server.Client(), http.MethodPost, server.URL+"/api/bookmarks", valid)
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate status = %d", response.StatusCode)
	}
	response.Body.Close()
}

func TestBookmarkPreviewUsesHTMLMetadata(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><title>Operations Console</title><link rel="icon" href="/assets/ops.svg"></head></html>`)
	}))
	defer target.Close()

	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	appServer := httptest.NewServer(NewHandler(store, ""))
	defer appServer.Close()

	response := request(t, appServer.Client(), http.MethodPost, appServer.URL+"/api/bookmarks/preview", map[string]string{"url": target.URL})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("preview status = %d: %s", response.StatusCode, readBody(t, response))
	}
	var preview struct {
		URL     string `json:"url"`
		Title   string `json:"title"`
		IconURL string `json:"iconUrl"`
	}
	decodeResponse(t, response, &preview)
	if preview.URL != target.URL {
		t.Fatalf("URL = %q", preview.URL)
	}
	if preview.Title != "Operations Console" {
		t.Fatalf("title = %q", preview.Title)
	}
	if preview.IconURL != target.URL+"/assets/ops.svg" {
		t.Fatalf("icon URL = %q", preview.IconURL)
	}
}

func TestBookmarkPreviewFallsBackWhenFetchFails(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer target.Close()

	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	appServer := httptest.NewServer(NewHandler(store, ""))
	defer appServer.Close()

	response := request(t, appServer.Client(), http.MethodPost, appServer.URL+"/api/bookmarks/preview", map[string]string{"url": target.URL})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("preview status = %d: %s", response.StatusCode, readBody(t, response))
	}
	var preview struct {
		Title   string `json:"title"`
		IconURL string `json:"iconUrl"`
	}
	decodeResponse(t, response, &preview)
	if preview.Title != "127" {
		t.Fatalf("fallback title = %q", preview.Title)
	}
	if preview.IconURL != target.URL+"/favicon.ico" {
		t.Fatalf("fallback icon URL = %q", preview.IconURL)
	}
}

func request(t *testing.T, client *http.Client, method, target string, body any) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, target, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func decodeResponse(t *testing.T, response *http.Response, destination any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(destination); err != nil {
		t.Fatal(err)
	}
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return string(data)
}

func idString(id int64) string {
	return fmt.Sprintf("%d", id)
}
