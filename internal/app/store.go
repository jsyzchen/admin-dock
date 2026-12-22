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
	ID            int64    `json:"id"`
	URL           string   `json:"url"`
	Title         string   `json:"title"`
	Environment   string   `json:"environment"`
	IconURL       string   `json:"iconUrl"`
	HasCustomIcon bool     `json:"hasCustomIcon"`
	Tags          []string `json:"tags"`
	Username      string   `json:"username"`
	Password      string   `json:"password"`
	Notes         string   `json:"notes"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

type BookmarkInput struct {
	URL             string   `json:"url"`
	Title           string   `json:"title"`
	Environment     string   `json:"environment"`
	IconURL         string   `json:"iconUrl"`
	IconData        string   `json:"iconData"`
	IconMime        string   `json:"iconMime"`
	ClearCustomIcon bool     `json:"clearCustomIcon"`
	Tags            []string `json:"tags"`
	Username        string   `json:"username"`
	Password        string   `json:"password"`
	Notes           string   `json:"notes"`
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
	if _, err := db.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		db.Close()
		return nil, err
	}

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
			username TEXT NOT NULL DEFAULT '',
			password TEXT NOT NULL DEFAULT '',
			notes TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_bookmarks_environment ON bookmarks(environment);
		CREATE INDEX IF NOT EXISTS idx_bookmarks_title ON bookmarks(title COLLATE NOCASE);
		CREATE TABLE IF NOT EXISTS bookmark_tags (
			bookmark_id INTEGER NOT NULL,
			tag TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (bookmark_id, tag),
			FOREIGN KEY (bookmark_id) REFERENCES bookmarks(id) ON DELETE CASCADE
		);
		CREATE INDEX IF NOT EXISTS idx_bookmark_tags_tag ON bookmark_tags(tag COLLATE NOCASE);
		CREATE TABLE IF NOT EXISTS app_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);
	`)
	if err != nil {
		return err
	}
	return s.ensureBookmarkColumns()
}

func (s *Store) ensureBookmarkColumns() error {
	rows, err := s.db.Query("PRAGMA table_info(bookmarks)")
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var defaultValue sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		existing[strings.ToLower(name)] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	migrations := []struct {
		column string
		ddl    string
	}{
		{"username", "ALTER TABLE bookmarks ADD COLUMN username TEXT NOT NULL DEFAULT ''"},
		{"password", "ALTER TABLE bookmarks ADD COLUMN password TEXT NOT NULL DEFAULT ''"},
		{"notes", "ALTER TABLE bookmarks ADD COLUMN notes TEXT NOT NULL DEFAULT ''"},
	}
	for _, m := range migrations {
		if existing[m.column] {
			continue
		}
		if _, err := s.db.Exec(m.ddl); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetOrCreateMeta(key string, generate func() (string, error)) (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_meta WHERE key = ?", key).Scan(&value)
	if err == nil {
		return value, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	generated, err := generate()
	if err != nil {
		return "", err
	}
	if _, err := s.db.Exec("INSERT OR IGNORE INTO app_meta (key, value) VALUES (?, ?)", key, generated); err != nil {
		return "", err
	}
	if err := s.db.QueryRow("SELECT value FROM app_meta WHERE key = ?", key).Scan(&value); err != nil {
		return "", err
	}
	return value, nil
}

func (s *Store) List() ([]Bookmark, error) {
	rows, err := s.db.Query(`
		SELECT id, url, title, environment, icon_url,
		       CASE WHEN icon_data IS NULL THEN 0 ELSE 1 END,
		       username, password, notes,
		       created_at, updated_at
		FROM bookmarks
		ORDER BY title COLLATE NOCASE, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bookmarks := make([]Bookmark, 0)
	indexByID := make(map[int64]int)
	for rows.Next() {
		var bookmark Bookmark
		if err := rows.Scan(
			&bookmark.ID, &bookmark.URL, &bookmark.Title, &bookmark.Environment,
			&bookmark.IconURL, &bookmark.HasCustomIcon,
			&bookmark.Username, &bookmark.Password, &bookmark.Notes,
			&bookmark.CreatedAt, &bookmark.UpdatedAt,
		); err != nil {
			return nil, err
		}
		bookmark.Tags = make([]string, 0)
		indexByID[bookmark.ID] = len(bookmarks)
		bookmarks = append(bookmarks, bookmark)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if len(bookmarks) == 0 {
		return bookmarks, nil
	}

	tagRows, err := s.db.Query(`
		SELECT bookmark_id, tag
		FROM bookmark_tags
		ORDER BY bookmark_id, sort_order, tag
	`)
	if err != nil {
		return nil, err
	}
	defer tagRows.Close()

	for tagRows.Next() {
		var bookmarkID int64
		var tag string
		if err := tagRows.Scan(&bookmarkID, &tag); err != nil {
			return nil, err
		}
		if idx, ok := indexByID[bookmarkID]; ok {
			bookmarks[idx].Tags = append(bookmarks[idx].Tags, tag)
		}
	}
	return bookmarks, tagRows.Err()
}

func (s *Store) Get(id int64) (Bookmark, error) {
	var bookmark Bookmark
	err := s.db.QueryRow(`
		SELECT id, url, title, environment, icon_url,
		       CASE WHEN icon_data IS NULL THEN 0 ELSE 1 END,
		       username, password, notes,
		       created_at, updated_at
		FROM bookmarks WHERE id = ?
	`, id).Scan(
		&bookmark.ID, &bookmark.URL, &bookmark.Title, &bookmark.Environment,
		&bookmark.IconURL, &bookmark.HasCustomIcon,
		&bookmark.Username, &bookmark.Password, &bookmark.Notes,
		&bookmark.CreatedAt, &bookmark.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Bookmark{}, ErrNotFound
	}
	if err != nil {
		return Bookmark{}, err
	}

	tags, err := s.listTags(id)
	if err != nil {
		return Bookmark{}, err
	}
	bookmark.Tags = tags
	return bookmark, nil
}

func (s *Store) listTags(bookmarkID int64) ([]string, error) {
	rows, err := s.db.Query(`
		SELECT tag FROM bookmark_tags
		WHERE bookmark_id = ?
		ORDER BY sort_order, tag
	`, bookmarkID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tags := make([]string, 0)
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func replaceTagsTx(tx *sql.Tx, bookmarkID int64, tags []string) error {
	if _, err := tx.Exec("DELETE FROM bookmark_tags WHERE bookmark_id = ?", bookmarkID); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(tags))
	order := 0
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO bookmark_tags (bookmark_id, tag, sort_order) VALUES (?, ?, ?)",
			bookmarkID, tag, order,
		); err != nil {
			return err
		}
		order++
	}
	return nil
}

func (s *Store) Create(input BookmarkInput, icon []byte) (Bookmark, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Bookmark{}, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.Exec(`
		INSERT INTO bookmarks (url, title, environment, icon_url, icon_data, icon_mime, username, password, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, input.URL, input.Title, input.Environment, input.IconURL, nullableBytes(icon), iconMime(icon, input.IconMime), input.Username, input.Password, input.Notes, now, now)
	if err != nil {
		return Bookmark{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return Bookmark{}, err
	}
	if err := replaceTagsTx(tx, id, input.Tags); err != nil {
		return Bookmark{}, err
	}
	if err := tx.Commit(); err != nil {
		return Bookmark{}, err
	}
	return s.Get(id)
}

func (s *Store) Update(id int64, input BookmarkInput, icon []byte) (Bookmark, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Bookmark{}, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var result sql.Result
	switch {
	case len(icon) > 0:
		result, err = tx.Exec(`
			UPDATE bookmarks
			SET url = ?, title = ?, environment = ?, icon_url = ?, icon_data = ?, icon_mime = ?, username = ?, password = ?, notes = ?, updated_at = ?
			WHERE id = ?
		`, input.URL, input.Title, input.Environment, input.IconURL, icon, input.IconMime, input.Username, input.Password, input.Notes, now, id)
	case input.ClearCustomIcon:
		result, err = tx.Exec(`
			UPDATE bookmarks
			SET url = ?, title = ?, environment = ?, icon_url = ?, icon_data = NULL, icon_mime = '', username = ?, password = ?, notes = ?, updated_at = ?
			WHERE id = ?
		`, input.URL, input.Title, input.Environment, input.IconURL, input.Username, input.Password, input.Notes, now, id)
	default:
		result, err = tx.Exec(`
			UPDATE bookmarks
			SET url = ?, title = ?, environment = ?, icon_url = ?, username = ?, password = ?, notes = ?, updated_at = ?
			WHERE id = ?
		`, input.URL, input.Title, input.Environment, input.IconURL, input.Username, input.Password, input.Notes, now, id)
	}
	if err != nil {
		return Bookmark{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Bookmark{}, err
	}
	if affected == 0 {
		return Bookmark{}, ErrNotFound
	}
	if err := replaceTagsTx(tx, id, input.Tags); err != nil {
		return Bookmark{}, err
	}
	if err := tx.Commit(); err != nil {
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

	tags, err := NormalizeTags(input.Tags)
	if err != nil {
		return input, err
	}
	input.Tags = tags

	input.Username = strings.TrimSpace(input.Username)
	if len([]rune(input.Username)) > 120 {
		return input, errors.New("用户名不能超过 120 个字符")
	}
	if len([]rune(input.Password)) > 256 {
		return input, errors.New("密码不能超过 256 个字符")
	}
	input.Notes = strings.TrimSpace(input.Notes)
	if len([]rune(input.Notes)) > 1000 {
		return input, errors.New("备注不能超过 1000 个字符")
	}
	return input, nil
}

func NormalizeTags(rawTags []string) ([]string, error) {
	tags := make([]string, 0, len(rawTags))
	seen := make(map[string]struct{}, len(rawTags))
	for _, raw := range rawTags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if len([]rune(tag)) > 30 {
			return nil, errors.New("每个标签不能超过 30 个字符")
		}
		key := strings.ToLower(tag)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		tags = append(tags, tag)
		if len(tags) > 10 {
			return nil, errors.New("最多添加 10 个标签")
		}
	}
	return tags, nil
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
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "unique constraint failed: bookmarks.url") ||
		(strings.Contains(lower, "unique constraint failed") && !strings.Contains(lower, "bookmark_tags"))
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
