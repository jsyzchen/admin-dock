package app

import (
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("bookmark not found")

type Bookmark struct {
	ID            int64  `json:"id"`
	URL           string `json:"url"`
	Title         string `json:"title"`
	Environment   string `json:"environment"`
	IconURL       string `json:"iconUrl"`
	HasCustomIcon bool   `json:"hasCustomIcon"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

type BookmarkInput struct {
	URL             string `json:"url"`
	Title           string `json:"title"`
	Environment     string `json:"environment"`
	IconURL         string `json:"iconUrl"`
	IconData        string `json:"iconData"`
	IconMime        string `json:"iconMime"`
	ClearCustomIcon bool   `json:"clearCustomIcon"`
}

type Store struct {
	db *sql.DB
}

func OpenStore(path string) (*Store, error) {
	if path != ":memory:" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		path = absolute
	}

	dsn := path
	if path != ":memory:" {
		dsn = "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS bookmarks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			url TEXT NOT NULL UNIQUE,
			title TEXT NOT NULL,
			environment TEXT NOT NULL DEFAULT 'prod' CHECK(environment IN ('prod', 'test', 'dev')),
			icon_url TEXT NOT NULL DEFAULT '',
			icon_data BLOB,
			icon_mime TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_bookmarks_environment ON bookmarks(environment);
		CREATE INDEX IF NOT EXISTS idx_bookmarks_title ON bookmarks(title COLLATE NOCASE);
	`)
	return err
}

func (s *Store) List() ([]Bookmark, error) {
	rows, err := s.db.Query(`
		SELECT id, url, title, environment, icon_url,
		       CASE WHEN icon_data IS NULL THEN 0 ELSE 1 END,
		       created_at, updated_at
		FROM bookmarks
		ORDER BY title COLLATE NOCASE, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bookmarks := make([]Bookmark, 0)
	for rows.Next() {
		var bookmark Bookmark
		if err := rows.Scan(&bookmark.ID, &bookmark.URL, &bookmark.Title, &bookmark.Environment, &bookmark.IconURL, &bookmark.HasCustomIcon, &bookmark.CreatedAt, &bookmark.UpdatedAt); err != nil {
			return nil, err
		}
		bookmarks = append(bookmarks, bookmark)
	}
	return bookmarks, rows.Err()
}

func (s *Store) Get(id int64) (Bookmark, error) {
	var bookmark Bookmark
	err := s.db.QueryRow(`
		SELECT id, url, title, environment, icon_url,
		       CASE WHEN icon_data IS NULL THEN 0 ELSE 1 END,
		       created_at, updated_at
		FROM bookmarks WHERE id = ?
	`, id).Scan(&bookmark.ID, &bookmark.URL, &bookmark.Title, &bookmark.Environment, &bookmark.IconURL, &bookmark.HasCustomIcon, &bookmark.CreatedAt, &bookmark.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Bookmark{}, ErrNotFound
	}
	return bookmark, err
}

func (s *Store) Create(input BookmarkInput, icon []byte) (Bookmark, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.Exec(`
		INSERT INTO bookmarks (url, title, environment, icon_url, icon_data, icon_mime, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, input.URL, input.Title, input.Environment, input.IconURL, nullableBytes(icon), iconMime(icon, input.IconMime), now, now)
	if err != nil {
		return Bookmark{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Bookmark{}, err
	}
	return s.Get(id)
}

func (s *Store) Update(id int64, input BookmarkInput, icon []byte) (Bookmark, error) {
	if _, err := s.Get(id); err != nil {
		return Bookmark{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var err error
	switch {
	case len(icon) > 0:
		_, err = s.db.Exec(`
			UPDATE bookmarks
			SET url = ?, title = ?, environment = ?, icon_url = ?, icon_data = ?, icon_mime = ?, updated_at = ?
			WHERE id = ?
		`, input.URL, input.Title, input.Environment, input.IconURL, icon, input.IconMime, now, id)
	case input.ClearCustomIcon:
		_, err = s.db.Exec(`
			UPDATE bookmarks
			SET url = ?, title = ?, environment = ?, icon_url = ?, icon_data = NULL, icon_mime = '', updated_at = ?
			WHERE id = ?
		`, input.URL, input.Title, input.Environment, input.IconURL, now, id)
	default:
		_, err = s.db.Exec(`
			UPDATE bookmarks
			SET url = ?, title = ?, environment = ?, icon_url = ?, updated_at = ?
			WHERE id = ?
		`, input.URL, input.Title, input.Environment, input.IconURL, now, id)
	}
	if err != nil {
		return Bookmark{}, err
	}
	return s.Get(id)
}

func (s *Store) Delete(id int64) error {
	result, err := s.db.Exec("DELETE FROM bookmarks WHERE id = ?", id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Icon(id int64) ([]byte, string, string, error) {
	var data []byte
	var mime, updatedAt string
	err := s.db.QueryRow("SELECT icon_data, icon_mime, updated_at FROM bookmarks WHERE id = ?", id).Scan(&data, &mime, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && len(data) == 0) {
		return nil, "", "", ErrNotFound
	}
	return data, mime, updatedAt, err
}

func NormalizeInput(input BookmarkInput) (BookmarkInput, error) {
	input.URL = strings.TrimSpace(input.URL)
	input.Title = strings.TrimSpace(input.Title)
	input.Environment = strings.ToLower(strings.TrimSpace(input.Environment))
	input.IconURL = strings.TrimSpace(input.IconURL)

	normalized, err := NormalizeURL(input.URL)
	if err != nil {
		return input, err
	}
	input.URL = normalized
	if input.Title == "" {
		return input, errors.New("请填写标题")
	}
	if len([]rune(input.Title)) > 120 {
		return input, errors.New("标题不能超过 120 个字符")
	}
	if input.Environment == "" {
		input.Environment = "prod"
	}
	if input.Environment != "prod" && input.Environment != "test" && input.Environment != "dev" {
		return input, errors.New("环境必须是 prod、test 或 dev")
	}
	if input.IconURL == "" {
		input.IconURL = FaviconURL(input.URL)
	} else {
		normalizedIconURL, err := NormalizeURL(input.IconURL)
		if err != nil {
			return input, errors.New("图标地址格式不正确")
		}
		input.IconURL = normalizedIconURL
	}
	return input, nil
}

func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("请填写网址")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return "", errors.New("请输入有效的网址")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("网址仅支持 http 或 https")
	}
	if parsed.User != nil {
		return "", errors.New("网址不能包含用户名或密码")
	}
	parsed.Fragment = ""
	return parsed.String(), nil
}

func FaviconURL(pageURL string) string {
	parsed, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}
	parsed.Path = "/favicon.ico"
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

func SuggestedTitle(pageURL string) string {
	parsed, err := url.Parse(pageURL)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(parsed.Hostname(), "www.")
	label := strings.Split(host, ".")[0]
	label = strings.ReplaceAll(label, "-", " ")
	label = strings.ReplaceAll(label, "_", " ")
	return strings.Title(label) //nolint:staticcheck -- suitable for a short hostname fallback
}

func IsConflict(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique constraint failed")
}

func nullableBytes(data []byte) any {
	if len(data) == 0 {
		return nil
	}
	return data
}

func iconMime(data []byte, mime string) string {
	if len(data) == 0 {
		return ""
	}
	return mime
}

func ParseID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}
