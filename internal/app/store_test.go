package app

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStoreTagsCredentialsAndCascade(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	input, err := NormalizeInput(BookmarkInput{
		URL:         "grafana.internal",
		Title:       "Grafana",
		Environment: "prod",
		Tags:        []string{" 监控 ", "Ops", "ops", "", "核心"},
		Username:    "  admin  ",
		Password:    "  keep spaces  ",
		Notes:       "  第一行\n第二行  ",
	})
	if err != nil {
		t.Fatalf("NormalizeInput: %v", err)
	}

	created, err := store.Create(input, nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	wantTags := []string{"监控", "Ops", "核心"}
	if !reflect.DeepEqual(created.Tags, wantTags) {
		t.Fatalf("created.Tags = %#v, want %#v", created.Tags, wantTags)
	}
	if created.Username != "admin" {
		t.Fatalf("created.Username = %q, want %q", created.Username, "admin")
	}
	if created.Password != "  keep spaces  " {
		t.Fatalf("created.Password = %q, want spaces preserved", created.Password)
	}
	if created.Notes != "第一行\n第二行" {
		t.Fatalf("created.Notes = %q", created.Notes)
	}

	list, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || !reflect.DeepEqual(list[0].Tags, wantTags) || list[0].Password != "  keep spaces  " {
		t.Fatalf("unexpected list[0]: %#v", list[0])
	}

	updateInput, err := NormalizeInput(BookmarkInput{
		URL:         created.URL,
		Title:       "Grafana Updated",
		Environment: "test",
		Tags:        []string{"日志", "告警"},
		Username:    "ops",
		Password:    "new-pass",
		Notes:       "新备注",
	})
	if err != nil {
		t.Fatalf("NormalizeInput update: %v", err)
	}

	updated, err := store.Update(created.ID, updateInput, nil)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !reflect.DeepEqual(updated.Tags, []string{"日志", "告警"}) {
		t.Fatalf("updated.Tags = %#v", updated.Tags)
	}
	if updated.Username != "ops" || updated.Password != "new-pass" || updated.Notes != "新备注" {
		t.Fatalf("unexpected updated fields: %#v", updated)
	}

	if err := store.Delete(created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	var remainingTags int
	if err := store.db.QueryRow("SELECT COUNT(*) FROM bookmark_tags").Scan(&remainingTags); err != nil {
		t.Fatal(err)
	}
	if remainingTags != 0 {
		t.Fatalf("expected bookmark_tags cascade delete, got %d rows", remainingTags)
	}
}

func TestStoreLegacyMigration(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE bookmarks (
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
		INSERT INTO bookmarks (url, title, environment, icon_url, created_at, updated_at)
		VALUES ('https://legacy.example.com', 'Legacy', 'prod', 'https://legacy.example.com/favicon.ico', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
	`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	store, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore on legacy db: %v", err)
	}
	defer store.Close()

	bookmarks, err := store.List()
	if err != nil {
		t.Fatalf("List after migration: %v", err)
	}
	if len(bookmarks) != 1 {
		t.Fatalf("len(bookmarks) = %d, want 1", len(bookmarks))
	}
	if bookmarks[0].Tags == nil || len(bookmarks[0].Tags) != 0 {
		t.Fatalf("expected empty non-nil tags slice, got %#v", bookmarks[0].Tags)
	}
	if bookmarks[0].Username != "" || bookmarks[0].Password != "" || bookmarks[0].Notes != "" {
		t.Fatalf("expected empty credential fields, got %#v", bookmarks[0])
	}
}

func TestNormalizeInputTagAndFieldLimits(t *testing.T) {
	tooManyTags := make([]string, 11)
	for i := range tooManyTags {
		tooManyTags[i] = "tag-" + string(rune('a'+i))
	}
	if _, err := NormalizeInput(BookmarkInput{
		URL:   "https://example.com",
		Title: "Test",
		Tags:  tooManyTags,
	}); err == nil {
		t.Fatal("expected error for >10 tags")
	}

	if _, err := NormalizeInput(BookmarkInput{
		URL:   "https://example.com",
		Title: "Test",
		Tags:  []string{strings.Repeat("标", 31)},
	}); err == nil {
		t.Fatal("expected error for >30 rune tag")
	}

	if _, err := NormalizeInput(BookmarkInput{
		URL:      "https://example.com",
		Title:    "Test",
		Username: strings.Repeat("u", 121),
	}); err == nil {
		t.Fatal("expected error for >120 rune username")
	}

	if _, err := NormalizeInput(BookmarkInput{
		URL:      "https://example.com",
		Title:    "Test",
		Password: strings.Repeat("p", 257),
	}); err == nil {
		t.Fatal("expected error for >256 rune password")
	}

	if _, err := NormalizeInput(BookmarkInput{
		URL:   "https://example.com",
		Title: "Test",
		Notes: strings.Repeat("备", 1001),
	}); err == nil {
		t.Fatal("expected error for >1000 rune notes")
	}
}

func TestStoreGetOrCreateMeta(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	calls := 0
	gen := func() (string, error) {
		calls++
		return "secret-value", nil
	}

	v1, err := store.GetOrCreateMeta("auth_secret", gen)
	if err != nil || v1 != "secret-value" {
		t.Fatalf("first GetOrCreateMeta = %q, %v", v1, err)
	}
	v2, err := store.GetOrCreateMeta("auth_secret", gen)
	if err != nil || v2 != "secret-value" {
		t.Fatalf("second GetOrCreateMeta = %q, %v", v2, err)
	}
	if calls != 1 {
		t.Fatalf("generate called %d times, want 1", calls)
	}
}
