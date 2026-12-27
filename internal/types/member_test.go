package types

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func memberFixtureLoad(t *testing.T, files map[string]string) ([]Member, error) {
	t.Helper()
	source := make(fstest.MapFS, len(files))
	for name, content := range files {
		source[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return LoadMembers(source)
}

func memberFixtureMoment(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func memberFixturePost(author, title, path string, date time.Time) *Post {
	return &Post{
		Path: path,
		Main: &Document{Metadata: Metadata{
			Author:      author,
			Title:       title,
			Description: title + " description",
			Language:    LangEnglish,
			Path:        path,
			Date:        date,
		}},
	}
}

func TestMemberProfileLoaderAbsentMembersDir(t *testing.T) {
	members, err := LoadMembers(fstest.MapFS{})
	if err != nil {
		t.Fatalf("LoadMembers empty FS: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("expected no members, got %v", members)
	}
}

func TestMemberProfileLoaderSortedHandlesFromDirectories(t *testing.T) {
	members, err := memberFixtureLoad(t, map[string]string{
		"members/bob/profile.json":   `{"name":"Bob"}`,
		"members/alice/profile.json": `{"name":"Alice","bio":"Builder.","avatar":"https://example.com/alice.png","links":[{"label":"GitHub","url":"https://github.com/alice"}],"projects":[{"name":"Proj","url":"https://example.com/proj","description":"A project.","role":"Author"}],"talks":[{"title":"A Talk","event":"Conf","date":"2025-01-01","url":"https://example.com/talk"}],"authors":["Alice Dev"],"translations":{"ko":{"name":"앨리스","bio":"한국어 소개"}}}`,
	})
	if err != nil {
		t.Fatalf("LoadMembers: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(members))
	}
	if members[0].Handle != "alice" || members[1].Handle != "bob" {
		t.Fatalf("expected sorted handles [alice bob], got %q %q", members[0].Handle, members[1].Handle)
	}
	alice := members[0]
	if alice.Name != "Alice" || alice.Bio != "Builder." || alice.Avatar != "https://example.com/alice.png" {
		t.Fatalf("unexpected alice profile: %+v", alice)
	}
	if len(alice.Links) != 1 || alice.Links[0].Label != "GitHub" || alice.Links[0].URL != "https://github.com/alice" {
		t.Fatalf("unexpected alice links: %+v", alice.Links)
	}
	if len(alice.Projects) != 1 || alice.Projects[0].Name != "Proj" || alice.Projects[0].Role != "Author" {
		t.Fatalf("unexpected alice projects: %+v", alice.Projects)
	}
	if len(alice.Talks) != 1 || alice.Talks[0].Title != "A Talk" || alice.Talks[0].Date != "2025-01-01" {
		t.Fatalf("unexpected alice talks: %+v", alice.Talks)
	}
	if len(alice.Authors) != 1 || alice.Authors[0] != "Alice Dev" {
		t.Fatalf("unexpected alice authors: %v", alice.Authors)
	}
	if alice.Translations["ko"].Name != "앨리스" {
		t.Fatalf("unexpected alice ko translation: %+v", alice.Translations)
	}
	if members[1].Name != "Bob" || members[1].Bio != "" || len(members[1].Links) != 0 {
		t.Fatalf("minimal profile should load with absent optional data: %+v", members[1])
	}
}

func TestMemberProfileLoaderRejectsInvalidContent(t *testing.T) {
	cases := map[string]string{
		"unknown field":             `{"name":"Alice","bogus":1}`,
		"handle field":              `{"handle":"alice","name":"Alice"}`,
		"trailing data":             `{"name":"Alice"} {"name":"Other"}`,
		"duplicate key":             `{"name":"Alice","name":"Other"}`,
		"malformed json":            `{"name":`,
		"top level array":           `[{"name":"Alice"}]`,
		"empty author alias":        `{"name":"Alice","authors":[""]}`,
		"empty project name":        `{"name":"Alice","projects":[{"url":"https://example.com"}]}`,
		"empty link label":          `{"name":"Alice","links":[{"label":"","url":"https://example.com"}]}`,
		"unsupported translation":   `{"name":"Alice","translations":{"xx":{"name":"X"}}}`,
		"control character in name": `{"name":"Al\u0001ice"}`,
		"missing name":              `{"bio":"No name."}`,
		"invalid talk date":         `{"name":"A","talks":[{"title":"T","date":"March 2025"}]}`,
	}
	for name, profile := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := memberFixtureLoad(t, map[string]string{
				"members/alice/profile.json": profile,
			})
			if err == nil {
				t.Fatalf("expected error for profile %s", profile)
			}
		})
	}
	t.Run("invalid handle", func(t *testing.T) {
		_, err := memberFixtureLoad(t, map[string]string{
			"members/bad handle!/profile.json": `{"name":"Bad"}`,
		})
		if err == nil {
			t.Fatal("expected error for invalid handle directory")
		}
	})
}

func TestMemberProfileLoaderURLPolicy(t *testing.T) {
	valid := `{"name":"Alice","avatar":"/assets/alice.png","links":[{"label":"Email","url":"mailto:alice@example.com"},{"label":"Site","url":"https://example.com/alice"}],"projects":[{"name":"Proj","url":"https://example.com/proj"}],"talks":[{"title":"Talk","url":"/talks/2025/"}]}`
	if _, err := memberFixtureLoad(t, map[string]string{"members/alice/profile.json": valid}); err != nil {
		t.Fatalf("valid URLs rejected: %v", err)
	}
	cases := map[string]string{
		"http link":           `{"name":"A","links":[{"label":"Web","url":"http://example.com"}]}`,
		"javascript avatar":   `{"name":"A","avatar":"javascript:alert(1)"}`,
		"protocol relative":   `{"name":"A","projects":[{"name":"P","url":"//evil.example/x"}]}`,
		"mailto project":      `{"name":"A","projects":[{"name":"P","url":"mailto:a@example.com"}]}`,
		"mailto avatar":       `{"name":"A","avatar":"mailto:a@example.com"}`,
		"relative avatar":     `{"name":"A","avatar":"avatars/a.png"}`,
		"invalid mailto link": `{"name":"A","links":[{"label":"Mail","url":"mailto:not-an-email"}]}`,
		"dot segment talk":    `{"name":"A","talks":[{"title":"T","url":"/a/../b"}]}`,
		"https with userinfo": `{"name":"A","avatar":"https://user:pass@example.com/a.png"}`,
		"data url link":       `{"name":"A","links":[{"label":"Data","url":"data:text/plain,hi"}]}`,
	}
	for name, profile := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := memberFixtureLoad(t, map[string]string{
				"members/alice/profile.json": profile,
			})
			if err == nil {
				t.Fatalf("expected error for profile %s", profile)
			}
		})
	}
}

func TestMemberProfileLoaderRejectsAmbiguousClaims(t *testing.T) {
	cases := map[string]map[string]string{
		"shared alias": {
			"members/alice/profile.json": `{"name":"Alice","authors":["Shared"]}`,
			"members/bob/profile.json":   `{"name":"Bob","authors":["shared"]}`,
		},
		"name collides with handle": {
			"members/alice/profile.json": `{"name":"Alice"}`,
			"members/bob/profile.json":   `{"name":"alice"}`,
		},
		"alias collides with handle": {
			"members/alice/profile.json": `{"name":"Alice"}`,
			"members/bob/profile.json":   `{"name":"Bob","authors":["@alice"]}`,
		},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := memberFixtureLoad(t, files); err == nil {
				t.Fatalf("expected ambiguous claim error for %v", files)
			}
		})
	}
}

func TestMemberProfileTranslationLanguages(t *testing.T) {
	members, err := memberFixtureLoad(t, map[string]string{
		"members/alice/profile.json": `{"name":"Alice","translations":{"ko":{"name":"앨리스"}}}`,
	})
	if err != nil {
		t.Fatalf("ko profile translation should load: %v", err)
	}
	if len(members) != 1 || members[0].Translations["ko"].Name != "앨리스" {
		t.Fatalf("unexpected members with ko translation: %+v", members)
	}

	_, err = memberFixtureLoad(t, map[string]string{
		"members/alice/profile.json": `{"name":"Alice","translations":{"nl":{"name":"Alice NL"}}}`,
	})
	if err == nil {
		t.Fatal("expected nl profile translation to be rejected")
	}
	msg := err.Error()
	if !strings.Contains(msg, `"nl"`) {
		t.Fatalf("expected error to mention %q, got %v", `"nl"`, err)
	}
	if !strings.Contains(msg, "supported") {
		t.Fatalf("expected error to mention supported languages, got %v", err)
	}
}

func TestMemberLocalizedFallbackAndCopyIsolation(t *testing.T) {
	member := Member{
		Handle: "alice",
		Name:   "Alice",
		Bio:    "English bio",
		Links:  []MemberLink{{Label: "Site", URL: "https://example.com"}},
		Translations: map[string]MemberTranslation{
			"en": {Name: "English Override", Bio: "English override bio"},
			"ko": {Name: "앨리스"},
		},
	}
	ko := member.Localized("ko")
	if ko.Name != "앨리스" {
		t.Fatalf("expected ko name override, got %q", ko.Name)
	}
	if ko.Bio != "English bio" {
		t.Fatalf("expected bio fallback to base, got %q", ko.Bio)
	}
	if got := member.Localized("fr"); got.Name != "Alice" || got.Bio != "English bio" {
		t.Fatalf("expected base fallback for untranslated language, got %+v", got)
	}
	if got := member.Localized(LangEnglish); got.Name != "English Override" || got.Bio != "English override bio" {
		t.Fatalf("expected English override member, got %+v", got)
	}
	if got := member.Localized(""); got.Name != "Alice" {
		t.Fatalf("expected base member for empty language, got %+v", got)
	}
	ko.Links[0].Label = "Changed"
	ko.Translations["ko"] = MemberTranslation{Name: "Changed"}
	if member.Links[0].Label != "Site" || member.Translations["ko"].Name != "앨리스" {
		t.Fatal("Localized must return an isolated copy")
	}
}

func TestMemberWritingAttributionHiddenAndOrdering(t *testing.T) {
	member := Member{Handle: "alice", Name: "Alice Smith", Authors: []string{"Alice Dev"}}
	hidden := memberFixturePost("alice", "Hidden Post", "/blog/hidden/", memberFixtureMoment(2025, 6, 1))
	hidden.Main.Metadata.Hidden = true
	posts := map[string]*Post{
		"p1": memberFixturePost("alice", "Handle Post", "/blog/handle/", memberFixtureMoment(2025, 1, 1)),
		"p2": memberFixturePost("@ALICE", "Mention Post", "/blog/mention/", memberFixtureMoment(2025, 3, 1)),
		"p3": memberFixturePost("alice smith", "Name Post", "/blog/name/", memberFixtureMoment(2025, 2, 1)),
		"p4": memberFixturePost("Alice Dev", "Alias Post", "/blog/alias/", memberFixtureMoment(2025, 4, 1)),
		"p5": memberFixturePost("Bob", "Other Post", "/blog/other/", memberFixtureMoment(2025, 5, 1)),
		"p6": hidden,
		"p7": memberFixturePost("Alice Smi", "Partial Post", "/blog/partial/", memberFixtureMoment(2025, 7, 1)),
	}
	articles := member.Writing(posts, LangEnglish)
	gotURLs := make([]string, 0, len(articles))
	for _, a := range articles {
		gotURLs = append(gotURLs, a.URL)
	}
	wantURLs := []string{"/blog/alias/", "/blog/mention/", "/blog/name/", "/blog/handle/"}
	if !reflect.DeepEqual(gotURLs, wantURLs) {
		t.Fatalf("attributed writing = %v, want %v", gotURLs, wantURLs)
	}
	if articles[0].Title != "Alias Post" || !articles[0].Date.Equal(memberFixtureMoment(2025, 4, 1)) {
		t.Fatalf("unexpected newest article: %+v", articles[0])
	}
}

func TestMemberWritingVariantAndFallbackPaths(t *testing.T) {
	date := memberFixtureMoment(2025, 1, 15)
	post := &Post{
		Path: "/blog/hello/",
		Main: &Document{Metadata: Metadata{
			Author: "alice", Title: "Hello", Description: "English description",
			Language: LangEnglish, Path: "/blog/hello/", Date: date,
		}},
		Translated: map[string]*Document{
			"ko": {Metadata: Metadata{
				Author: "alice", Title: "안녕하세요", Description: "한국어 설명",
				Language: LangKorean, Path: "/blog/hello/", Date: date,
			}},
			"xx": {Metadata: Metadata{
				Author: "alice", Title: "X Title", Description: "X description",
				Language: Lang("xx"), Path: "/blog/hello/", Date: date,
			}},
			"nl": {Metadata: Metadata{
				Author: "alice", Title: "Hallo", Description: "Nederlandse beschrijving",
				Language: LangDutch, Path: "/blog/hello/", Date: date,
			}},
		},
	}
	member := Member{Handle: "alice", Name: "Alice"}
	posts := map[string]*Post{"hello": post}

	ko := member.Writing(posts, LangKorean)
	if len(ko) != 1 || ko[0].Title != "안녕하세요" || ko[0].Description != "한국어 설명" || ko[0].URL != "/ko/blog/hello/" {
		t.Fatalf("expected emitted ko variant, got %+v", ko)
	}
	nl := member.Writing(posts, LangDutch)
	if len(nl) != 1 || nl[0].Title != "Hallo" || nl[0].URL != "/nl/blog/hello/" {
		t.Fatalf("expected emitted nl variant, got %+v", nl)
	}
	if got := member.Writing(posts, Lang("xx")); len(got) != 1 || got[0].Title != "Hello" || got[0].URL != "/blog/hello/" {
		t.Fatalf("lang %q: expected fallback to original article, got %+v", Lang("xx"), got)
	}
	for _, lang := range []Lang{LangFrench, LangEnglish, ""} {
		articles := member.Writing(posts, lang)
		if len(articles) != 1 || articles[0].Title != "Hello" || articles[0].URL != "/blog/hello/" {
			t.Fatalf("lang %q: expected fallback to original article, got %+v", lang, articles)
		}
	}
}

func TestMemberWritingBlogOnlyClassifier(t *testing.T) {
	member := Member{Handle: "alice", Name: "Alice"}
	date := memberFixtureMoment(2025, 1, 15)

	packagePage := memberFixturePost("alice", "Randflake", "/randflake", date)
	packagePage.Main.Metadata.GoPackage = "gosuda.org/randflake"
	blogPackagePage := memberFixturePost("alice", "Randflake", "/blog/posts/randflake/", date)
	blogPackagePage.Main.Metadata.GoPackage = "gosuda.org/randflake"
	dockerBlogPost := memberFixturePost("alice", "Docker in Docker inside gVisor with gvx", "/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03", date)
	dockerBlogPost.FilePath = "root/blog/docker-in-docker-inside-gvisor-with-gvx.md"
	dockerBlogPost.Main.Metadata.GoPackage = "z.gfire.dev/gvx"
	portalPackagePage := memberFixturePost("alice", "Portal Tunnel", "/blog/posts/portal-tunnel/", date)
	portalPackagePage.FilePath = "root/packages/portal-tunnel.md"
	portalPackagePage.Main.Metadata.GoPackage = "gosuda.org/portal"
	nearPrefixSource := memberFixturePost("alice", "Post", "/blog/posts/post/", date)
	nearPrefixSource.FilePath = "root/blogger/post.md"

	posts := map[string]*Post{
		"real-blog":         memberFixturePost("alice", "Why the Go Language", "/blog/posts/why-the-go-language-zdb70b280", date),
		"package-page":      packagePage,
		"blog-package-page": blogPackagePage,
		"near-prefix":       memberFixturePost("alice", "Near Prefix", "/blogx/hello/", date),
		"blog-root":         memberFixturePost("alice", "Blog Root", "/blog", date),
		"docker-blog":       dockerBlogPost,
		"portal-package":    portalPackagePage,
		"blogger-source":    nearPrefixSource,
	}

	articles := member.Writing(posts, LangEnglish)
	gotURLs := make([]string, 0, len(articles))
	for _, a := range articles {
		gotURLs = append(gotURLs, a.URL)
	}
	wantURLs := []string{
		"/blog/posts/docker-in-docker-inside-gvisor-with-gvx-z48916d03",
		"/blog/posts/why-the-go-language-zdb70b280",
	}
	if !reflect.DeepEqual(gotURLs, wantURLs) {
		t.Fatalf("blog-only articles = %v, want %v", gotURLs, wantURLs)
	}
}

func TestMemberWritingHiddenVariant(t *testing.T) {
	date := memberFixtureMoment(2025, 1, 15)
	post := memberFixturePost("alice", "Hello", "/blog/hello/", date)
	post.Translated = map[string]*Document{
		"ko": {Metadata: Metadata{
			Author: "alice", Title: "안녕하세요", Description: "한국어 설명",
			Language: LangKorean, Path: "/blog/hello/", Date: date, Hidden: true,
		}},
	}
	member := Member{Handle: "alice", Name: "Alice"}
	posts := map[string]*Post{"hello": post}

	if got := member.Writing(posts, LangKorean); len(got) != 0 {
		t.Fatalf("expected no article for hidden ko variant, got %+v", got)
	}
	got := member.Writing(posts, LangEnglish)
	if len(got) != 1 || got[0].Title != "Hello" || got[0].URL != "/blog/hello/" {
		t.Fatalf("expected English article for LangEnglish, got %+v", got)
	}
}

func TestMemberWritingAuthorChangeMovesArticle(t *testing.T) {
	alice := Member{Handle: "alice", Name: "Alice"}
	bob := Member{Handle: "bob", Name: "Bob"}
	post := memberFixturePost("alice", "Moving Post", "/blog/moving/", memberFixtureMoment(2025, 2, 2))
	posts := map[string]*Post{"moving": post}

	if got := alice.Writing(posts, LangEnglish); len(got) != 1 {
		t.Fatalf("expected article under alice before change, got %+v", got)
	}
	if got := bob.Writing(posts, LangEnglish); len(got) != 0 {
		t.Fatalf("expected no article under bob before change, got %+v", got)
	}
	post.Main.Metadata.Author = "Bob"
	if got := alice.Writing(posts, LangEnglish); len(got) != 0 {
		t.Fatalf("expected article to move away from alice, got %+v", got)
	}
	if got := bob.Writing(posts, LangEnglish); len(got) != 1 || got[0].URL != "/blog/moving/" {
		t.Fatalf("expected article under bob after change, got %+v", got)
	}
}
