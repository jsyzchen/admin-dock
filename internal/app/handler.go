package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const maxRequestBody = 3 << 20
const maxIconSize = 2 << 20

type handler struct {
	store     *Store
	staticDir string
	auth      *AuthManager
}

func NewHandler(store *Store, staticDir string) http.Handler {
	return NewHandlerWithAuth(store, staticDir, nil)
}

func NewHandlerWithAuth(store *Store, staticDir string, auth *AuthManager) http.Handler {
	h := &handler{store: store, staticDir: staticDir, auth: auth}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", h.health)
	mux.HandleFunc("/api/auth/status", h.authStatus)
	mux.HandleFunc("/api/auth/login", h.authLogin)
	mux.HandleFunc("/api/auth/logout", h.authLogout)
	mux.HandleFunc("/api/bookmarks/preview", h.requireAuth(h.preview))
	mux.HandleFunc("/api/bookmarks", h.requireAuth(h.bookmarks))
	mux.HandleFunc("/api/bookmarks/", h.requireAuth(h.bookmark))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在")
	})
	mux.HandleFunc("/", h.static)
	return securityHeaders(mux)
}

func (h *handler) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.auth.Enabled() {
			if _, ok := h.auth.AuthenticateRequest(r); !ok {
				setNoStore(w)
				writeError(w, http.StatusUnauthorized, "请先登录")
				return
			}
		}
		next(w, r)
	}
}

func (h *handler) authStatus(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if !h.auth.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":       false,
			"authenticated": true,
			"username":      "",
		})
		return
	}
	username, ok := h.auth.AuthenticateRequest(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":       true,
		"authenticated": ok,
		"username":      username,
	})
}

func (h *handler) authLogin(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !h.auth.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":       false,
			"authenticated": true,
			"username":      "",
		})
		return
	}
	if h.auth.IsRateLimited(r) {
		writeError(w, http.StatusTooManyRequests, "尝试次数过多，请稍后再试")
		return
	}
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.auth.VerifyCredentials(input.Username, input.Password) {
		h.auth.RecordFailure(r)
		writeError(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	h.auth.ClearFailures(r)
	h.auth.IssueSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":       true,
		"authenticated": true,
		"username":      h.auth.username,
	})
}

func (h *handler) authLogout(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	h.auth.ClearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handler) bookmarks(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	switch r.Method {
	case http.MethodGet:
		bookmarks, err := h.store.List()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "读取后台列表失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"bookmarks": bookmarks})
	case http.MethodPost:
		input, icon, err := decodeBookmarkInput(w, r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		bookmark, err := h.store.Create(input, icon)
		if IsConflict(err) {
			writeError(w, http.StatusConflict, "这个网址已经添加过了")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "添加后台失败")
			return
		}
		writeJSON(w, http.StatusCreated, bookmark)
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (h *handler) bookmark(w http.ResponseWriter, r *http.Request) {
	remainder := strings.TrimPrefix(r.URL.Path, "/api/bookmarks/")
	parts := strings.Split(strings.Trim(remainder, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "后台不存在")
		return
	}
	id, err := ParseID(parts[0])
	if err != nil {
		writeError(w, http.StatusNotFound, "后台不存在")
		return
	}
	if len(parts) == 2 && parts[1] == "icon" {
		h.icon(w, r, id)
		return
	}
	if len(parts) != 1 {
		setNoStore(w)
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}

	setNoStore(w)
	switch r.Method {
	case http.MethodPut:
		input, icon, err := decodeBookmarkInput(w, r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		bookmark, err := h.store.Update(id, input, icon)
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "后台不存在")
			return
		}
		if IsConflict(err) {
			writeError(w, http.StatusConflict, "这个网址已经添加过了")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "保存后台失败")
			return
		}
		writeJSON(w, http.StatusOK, bookmark)
	case http.MethodDelete:
		if err := h.store.Delete(id); errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "后台不存在")
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "删除后台失败")
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	default:
		methodNotAllowed(w, http.MethodPut, http.MethodDelete)
	}
}

func (h *handler) icon(w http.ResponseWriter, r *http.Request, id int64) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	data, contentType, updatedAt, err := h.store.Icon(id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "图标不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取图标失败")
		return
	}
	w.Header().Set("Content-Type", contentType)
	if h.auth.Enabled() {
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("Vary", "Cookie")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("ETag", fmt.Sprintf("%q", updatedAt))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *handler) preview(w http.ResponseWriter, r *http.Request) {
	setNoStore(w)
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var input struct {
		URL string `json:"url"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	normalized, err := NormalizeURL(input.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	title := SuggestedTitle(normalized)
	iconURL := FaviconURL(normalized)
	if metadata, fetchErr := FetchSiteMetadata(r.Context(), normalized); fetchErr == nil {
		if metadata.Title != "" {
			title = metadata.Title
		}
		if metadata.IconURL != "" {
			iconURL = metadata.IconURL
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"url":     normalized,
		"title":   title,
		"iconUrl": iconURL,
	})
}

func (h *handler) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, http.MethodGet, http.MethodHead)
		return
	}
	if h.staticDir == "" {
		writeError(w, http.StatusNotFound, "前端资源尚未构建")
		return
	}

	cleanPath := filepath.Clean("/" + r.URL.Path)
	requested := filepath.Join(h.staticDir, filepath.FromSlash(strings.TrimPrefix(cleanPath, "/")))
	if info, err := os.Stat(requested); err == nil && !info.IsDir() {
		http.ServeFile(w, r, requested)
		return
	}
	index := filepath.Join(h.staticDir, "index.html")
	if _, err := os.Stat(index); err != nil {
		writeError(w, http.StatusNotFound, "前端资源尚未构建，请先运行 npm run build")
		return
	}
	http.ServeFile(w, r, index)
}

func decodeBookmarkInput(w http.ResponseWriter, r *http.Request) (BookmarkInput, []byte, error) {
	var input BookmarkInput
	if err := decodeJSON(w, r, &input); err != nil {
		return input, nil, err
	}
	normalized, err := NormalizeInput(input)
	if err != nil {
		return input, nil, err
	}
	icon, err := decodeIcon(normalized.IconData, normalized.IconMime)
	if err != nil {
		return input, nil, err
	}
	return normalized, icon, nil
}

func decodeIcon(encoded, contentType string) ([]byte, error) {
	if encoded == "" {
		return nil, nil
	}
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || (mediaType != "image/png" && mediaType != "image/jpeg" && mediaType != "image/webp" && mediaType != "image/gif" && mediaType != "image/svg+xml") {
		return nil, errors.New("图标仅支持 PNG、JPG、WebP、GIF 或 SVG")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("图标内容无效")
	}
	if len(data) > maxIconSize {
		return nil, errors.New("图标不能超过 2 MB")
	}
	if len(data) == 0 {
		return nil, errors.New("图标内容为空")
	}
	return data, nil
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return errors.New("请求内容过大")
		}
		if errors.Is(err, io.EOF) {
			return errors.New("请求内容不能为空")
		}
		return errors.New("请求内容格式不正确")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("请求内容只能包含一个 JSON 对象")
	}
	return nil
}

func setNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func methodNotAllowed(w http.ResponseWriter, methods ...string) {
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeError(w, http.StatusMethodNotAllowed, "请求方法不支持")
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}
