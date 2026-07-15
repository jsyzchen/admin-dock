# Site Metadata Auto-Detection Design

## Goal

When a user enters a site URL, Admin Dock should populate the page title from the document `<title>` and discover the site's declared icon instead of assuming `/favicon.ico` is always present.

## Chosen approach

The existing `POST /api/bookmarks/preview` endpoint will fetch and parse the target page on the Go server. Browser-side fetching was rejected because cross-origin pages normally block it with CORS. Third-party favicon services were rejected as the primary path because they add privacy, availability, and network dependencies.

## Metadata flow

1. Normalize the submitted URL with the existing HTTP/HTTPS validation.
2. Fetch the page with a five-second timeout, an HTML `Accept` header, a descriptive user agent, a five-redirect limit, and a one-megabyte response cap.
3. Parse HTML using `golang.org/x/net/html`.
4. Normalize the document title by decoding HTML entities through the parser, collapsing whitespace, and limiting the result to the existing 120-character title limit.
5. Resolve icon links against the final response URL and an optional valid `<base href>`.
6. Prefer standard `rel="icon"`/`rel="shortcut icon"`, then `rel="apple-touch-icon"`.
7. If the page cannot be fetched, has no title, or declares no usable icon, retain the current hostname-derived title and origin `/favicon.ico` fallbacks. If an image still fails in the browser, the existing letter tile remains the final visual fallback.

The preview response keeps the normalized URL originally entered by the user rather than replacing it with a redirect target.

## Interaction rules

The current form already tracks whether the title was manually edited. Fetched titles only replace an empty or untouched title. A user-written title is never overwritten when the URL changes. The preview status text will make clear that both title and icon are being detected.

## Security and failure handling

Private and loopback destinations remain supported because Admin Dock is intended to navigate internal admin systems. To limit abuse and resource consumption, only HTTP/HTTPS URLs without embedded credentials are allowed; requests have a total timeout, bounded redirects, bounded HTML size, and reject unsupported redirect schemes. Failures degrade to deterministic fallbacks and do not prevent manual entry.

## Testing

Go tests will use local `httptest` servers to cover HTML title extraction, entity and whitespace normalization, relative and protocol-relative icon resolution, `<base href>`, icon priority, redirects, missing metadata, invalid icon schemes, oversized responses, and preview endpoint integration. Existing lifecycle and validation tests must continue to pass. The production frontend build and Docker configuration will also be verified.
