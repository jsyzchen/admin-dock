# Site Metadata Auto-Detection Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Populate bookmark titles and icon URLs from the target page's HTML metadata with safe deterministic fallbacks.

**Architecture:** Add a focused Go metadata fetcher that owns bounded HTTP retrieval and HTML parsing. The existing preview handler composes its result with hostname and `/favicon.ico` fallbacks, while the Vue form keeps its existing user-edit protection.

**Tech Stack:** Go 1.23, `net/http`, `golang.org/x/net/html`, `httptest`, Vue 3, Vite, Docker Compose.

---

### Task 1: Add HTML metadata parser tests

**Files:**
- Create: `internal/app/metadata_test.go`
- Create: `internal/app/metadata.go`

**Step 1: Write the failing tests**

Create table-driven tests around a local `httptest.Server` that call `FetchSiteMetadata(context.Background(), pageURL)` and assert:

- `<title>  Grafana &amp; Metrics\n</title>` becomes `Grafana & Metrics`.
- `<link rel="icon" href="/assets/icon.svg">` resolves against the final page URL.
- protocol-relative icon links inherit the page scheme.
- a valid `<base href="/static/">` changes relative icon resolution.
- standard icons win over apple-touch icons regardless of document order.
- `data:`, `javascript:`, and malformed icon URLs are ignored.
- a redirect uses the final response URL as the icon base.

Expected API:

```go
type SiteMetadata struct {
    Title   string
    IconURL string
}

func FetchSiteMetadata(ctx context.Context, pageURL string) (SiteMetadata, error)
```

**Step 2: Run tests to verify they fail**

Run: `go test ./internal/app -run 'TestFetchSiteMetadata'`

Expected: FAIL because `FetchSiteMetadata` does not exist.

**Step 3: Implement the minimal fetcher**

Implement `metadata.go` with:

- a five-second `http.Client` timeout;
- at most five redirects, each revalidated as HTTP/HTTPS without credentials;
- `Accept: text/html,application/xhtml+xml` and `User-Agent: Admin-Dock/1.0`;
- successful HTTP status validation;
- a one-megabyte body limit plus one byte to detect overflow;
- `html.Parse` tree traversal for title, base URL, and link nodes;
- rel-token matching rather than substring matching;
- URL resolution through `url.URL.ResolveReference`;
- HTTP/HTTPS-only icon output;
- whitespace collapse and 120-rune title truncation.

**Step 4: Run tests to verify they pass**

Run: `go test ./internal/app -run 'TestFetchSiteMetadata'`

Expected: PASS.

**Step 5: Commit**

```bash
git add go.mod go.sum internal/app/metadata.go internal/app/metadata_test.go
git commit -m "feat: fetch site metadata from html"
```

### Task 2: Cover fetch limits and fallbacks

**Files:**
- Modify: `internal/app/metadata_test.go`
- Modify: `internal/app/metadata.go`

**Step 1: Write failing boundary tests**

Add tests proving that non-2xx responses, unsupported content, oversized HTML, more than five redirects, and request timeouts return errors without unbounded reads or redirect loops.

**Step 2: Run tests to verify they fail correctly**

Run: `go test ./internal/app -run 'TestFetchSiteMetadata_(Rejects|Limits|TimesOut)'`

Expected: at least one FAIL for each unimplemented boundary.

**Step 3: Implement only the missing guards**

Return descriptive internal errors for each boundary. Do not expose fetch details to the browser or remove support for private/loopback admin URLs.

**Step 4: Run tests**

Run: `go test ./internal/app -run 'TestFetchSiteMetadata'`

Expected: PASS.

**Step 5: Commit**

```bash
git add internal/app/metadata.go internal/app/metadata_test.go
git commit -m "test: bound site metadata fetching"
```

### Task 3: Integrate metadata into bookmark preview

**Files:**
- Modify: `internal/app/handler.go:150-176`
- Modify: `internal/app/handler_test.go`

**Step 1: Write a failing preview endpoint test**

Start a local target server serving a real title and relative icon, call `POST /api/bookmarks/preview`, and assert the response contains the normalized submitted URL, extracted title, and resolved icon. Add a second target that fails and assert the endpoint still returns the hostname-derived title and `/favicon.ico`.

**Step 2: Run the focused test**

Run: `go test ./internal/app -run 'TestBookmarkPreview'`

Expected: FAIL because the endpoint still returns only deterministic fallbacks.

**Step 3: Update the preview handler**

Initialize the response with `SuggestedTitle(normalized)` and `FaviconURL(normalized)`. Call `FetchSiteMetadata(r.Context(), normalized)` and overwrite only non-empty metadata fields. Keep fetch failures non-fatal so manual entry continues to work.

**Step 4: Run all Go tests**

Run: `go test ./...`

Expected: PASS.

**Step 5: Commit**

```bash
git add internal/app/handler.go internal/app/handler_test.go
git commit -m "feat: use html metadata in bookmark preview"
```

### Task 4: Clarify frontend behavior and documentation

**Files:**
- Modify: `client/src/components/BookmarkModal.vue:40-104`
- Modify: `README.md`

**Step 1: Record the expected UI behavior**

Verify from the existing code that `titleTouched` prevents a preview response from overwriting a user-entered title. Change only the status copy from generic URL detection to explicit site title/icon detection.

**Step 2: Update documentation**

Document that Admin Dock reads `<title>` and declared icon links, falls back to `/favicon.ico`, and finally displays a generated letter tile. Mention the bounded server-side page request in the security notes.

**Step 3: Build and test**

Run: `npm run build`

Expected: Vite production build succeeds.

Run: `go test ./...`

Expected: PASS.

**Step 4: Commit**

```bash
git add client/src/components/BookmarkModal.vue README.md
git commit -m "docs: explain site metadata detection"
```

### Task 5: Production verification

**Files:**
- Verify: `docker-compose.yml`
- Verify: `Dockerfile`

**Step 1: Run static verification**

Run: `go vet ./...`

Expected: PASS.

Run: `docker compose config --quiet`

Expected: exit status 0.

**Step 2: Rebuild without deleting the data volume**

Run: `ADMIN_DOCK_PORT=4175 docker compose up -d --build`

Expected: image builds, the existing named volume remains attached, and the container becomes healthy.

**Step 3: Verify the API and form in a real browser**

Open `http://127.0.0.1:4175`, add a URL served by a controlled fixture, and verify the fetched title and linked icon appear. Then manually edit the title, change the URL, and verify the manual title is preserved.

**Step 4: Final commit if verification produced tracked changes**

Commit only intentional tracked changes; do not add browser artifacts.
