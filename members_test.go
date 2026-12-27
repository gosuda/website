package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gosuda.org/website/internal/types"
	"gosuda.org/website/view/layout"
)

const testMemberProfile = `{
  "name": "Test Person",
  "bio": "Base bio about testing.",
  "avatar": "/assets/test-avatar.png",
  "links": [
    {"label": "GitHub", "url": "https://github.com/tester"},
    {"label": "Email", "url": "mailto:tester@example.com"}
  ],
  "projects": [
    {"name": "Test Project", "url": "https://example.com/project", "description": "A test project.", "role": "Contributor"}
  ],
  "talks": [
    {"title": "Test Talk", "event": "Test Conference 2025", "date": "2025-03-01", "url": "https://example.com/talk"}
  ],
  "authors": ["Alt Byline"],
  "translations": {
    "ko": {"name": "테스트 인물", "bio": "테스트 소개입니다."}
  }
}`

func writeTestProfile(t *testing.T, root string, handle string, body string) {
	t.Helper()
	dir := filepath.Join(root, "members", handle)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "profile.json"), []byte(body), 0644); err != nil {
		t.Fatalf("write profile %s: %v", handle, err)
	}
}

func testMemberPost(id string, title string, author string, date time.Time, hidden bool, koTitle string) *types.Post {
	main := &types.Document{
		Type:     types.DocumentTypeMarkdown,
		Markdown: "# " + title,
		Metadata: types.Metadata{
			ID:          id,
			Title:       title,
			Description: title + " description",
			Author:      author,
			Language:    "en",
			Date:        date,
			Path:        "/blog/posts/" + id,
			Hidden:      hidden,
		},
	}
	post := &types.Post{
		ID:        id,
		Path:      "/blog/posts/" + id,
		Main:      main,
		CreatedAt: date,
		UpdatedAt: date,
		Translated: map[string]*types.Document{
			"en": main,
		},
	}
	if koTitle != "" {
		post.Translated["ko"] = &types.Document{
			Type:     types.DocumentTypeMarkdown,
			Markdown: "# " + koTitle,
			Metadata: types.Metadata{
				ID:          id,
				Title:       koTitle,
				Description: koTitle + " 설명",
				Author:      author,
				Language:    "ko",
				Date:        date,
				Path:        "/blog/posts/" + id,
			},
		}
	}
	return post
}

func testMemberPosts() map[string]*types.Post {
	posts := map[string]*types.Post{}
	add := func(p *types.Post) { posts[p.ID] = p }
	add(testMemberPost("post-at", "Alpha Post", "@tester", time.Date(2025, 3, 2, 0, 0, 0, 0, time.UTC), false, "알파 글"))
	add(testMemberPost("post-name", "Beta Post", "test person", time.Date(2025, 2, 2, 0, 0, 0, 0, time.UTC), false, ""))
	add(testMemberPost("post-alias", "Gamma Post", "Alt Byline", time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), false, "감마 글"))
	add(testMemberPost("post-hidden", "Secret Draft", "@tester", time.Date(2025, 4, 2, 0, 0, 0, 0, time.UTC), true, "비밀 글"))
	add(testMemberPost("post-other", "Other Post", "someone else", time.Date(2025, 5, 2, 0, 0, 0, 0, time.UTC), false, "남의 글"))
	return posts
}

func readGenerated(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read generated %s: %v", path, err)
	}
	return string(data)
}

func TestLoadMembersTempProfiles(t *testing.T) {
	root := t.TempDir()
	writeTestProfile(t, root, "zeta", `{"name": "Zeta Person", "bio": "Zeta bio."}`)
	writeTestProfile(t, root, "alpha", `{"name": "Alpha Person", "bio": "Alpha bio."}`)

	members, err := types.LoadMembers(os.DirFS(root))
	if err != nil {
		t.Fatalf("LoadMembers: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(members))
	}
	if members[0].Handle != "alpha" || members[1].Handle != "zeta" {
		t.Fatalf("expected members sorted by handle, got %q, %q", members[0].Handle, members[1].Handle)
	}
	if members[0].Name != "Alpha Person" {
		t.Fatalf("expected handle derived from directory, got name %q", members[0].Name)
	}
}

func TestLoadMembersAbsentDirectory(t *testing.T) {
	members, err := types.LoadMembers(os.DirFS(t.TempDir()))
	if err != nil {
		t.Fatalf("LoadMembers on empty root: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("expected empty collection, got %d members", len(members))
	}
}

func TestCheckedInMemberProfiles(t *testing.T) {
	members, err := types.LoadMembers(os.DirFS(rootDir))
	if err != nil {
		t.Fatalf("invalid checked-in member profiles under %s (members/*/profile.json): %v", rootDir, err)
	}
	t.Logf("loaded %d valid checked-in member profiles", len(members))
}

func TestLoadMembersRejectsInvalidProfiles(t *testing.T) {
	cases := map[string]string{
		"handle property": `{"handle": "tester", "name": "Test Person", "bio": "Bio."}`,
		"http link":       `{"name": "Test Person", "bio": "Bio.", "links": [{"label": "Site", "url": "http://example.com"}]}`,
		"javascript link": `{"name": "Test Person", "bio": "Bio.", "links": [{"label": "Site", "url": "javascript:alert(1)"}]}`,
		"mailto project":  `{"name": "Test Person", "bio": "Bio.", "projects": [{"name": "P", "url": "mailto:tester@example.com"}]}`,
		"http talk":       `{"name": "Test Person", "bio": "Bio.", "talks": [{"title": "T", "event": "E", "date": "2025-03-01", "url": "http://example.com/talk"}]}`,
		"malformed json":  `{"name": "Test Person",`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeTestProfile(t, root, "tester", body)
			if _, err := types.LoadMembers(os.DirFS(root)); err == nil {
				t.Fatalf("expected LoadMembers to reject %s profile", name)
			}
		})
	}
}

func TestGenerateMembersRendersLocalizedPages(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "dist")
	writeTestProfile(t, root, "tester", testMemberProfile)
	writeTestProfile(t, root, "alpha", `{"name": "Alpha Person", "bio": "Alpha bio."}`)

	if err := generateMembers(testMemberPosts(), os.DirFS(root), outDir, "https://gosuda.org"); err != nil {
		t.Fatalf("generateMembers: %v", err)
	}

	enProfile := readGenerated(t, filepath.Join(outDir, "members", "tester", "index.html"))
	enPrefixed := readGenerated(t, filepath.Join(outDir, "en", "members", "tester", "index.html"))
	koProfile := readGenerated(t, filepath.Join(outDir, "ko", "members", "tester", "index.html"))
	enDir := readGenerated(t, filepath.Join(outDir, "members", "index.html"))
	koDir := readGenerated(t, filepath.Join(outDir, "ko", "members", "index.html"))

	if enProfile != enPrefixed {
		t.Fatal("expected English profile at prefixed and unprefixed paths to match")
	}

	for _, want := range []string{
		`rel="canonical"`,
		`href="https://gosuda.org/members/tester/"`,
	} {
		if !strings.Contains(enProfile, want) {
			t.Errorf("en profile missing %q", want)
		}
	}
	if !strings.Contains(koProfile, `href="https://gosuda.org/ko/members/tester/"`) {
		t.Errorf("ko profile missing ko canonical")
	}

	for _, lang := range types.SupportedLanguages {
		if !strings.Contains(enProfile, `hreflang="`+lang+`"`) {
			t.Errorf("en profile missing hreflang for %s", lang)
		}
	}
	if !strings.Contains(enProfile, `hreflang="x-default"`) {
		t.Errorf("en profile missing x-default hreflang")
	}
	if !strings.Contains(enProfile, `href="https://gosuda.org/members/tester/"`) ||
		!strings.Contains(koProfile, `href="https://gosuda.org/ko/members/tester/"`) {
		t.Errorf("expected hreflang pairings for en and ko profiles")
	}
	if !strings.Contains(enDir, `href="https://gosuda.org/members/"`) ||
		!strings.Contains(koDir, `href="https://gosuda.org/ko/members/"`) {
		t.Errorf("expected directory canonical pairings")
	}

	for _, want := range []string{`"ProfilePage"`, `"Person"`, `"mainEntity"`} {
		if !strings.Contains(enProfile, want) {
			t.Errorf("en profile JSON-LD missing %s", want)
		}
	}
	if strings.Contains(enProfile, `"TechArticle"`) {
		t.Errorf("en profile must not use TechArticle JSON-LD")
	}
	if !strings.Contains(enDir, `"CollectionPage"`) {
		t.Errorf("directory missing CollectionPage JSON-LD")
	}
	if strings.Contains(enDir, `"TechArticle"`) || strings.Contains(enDir, `"ProfilePage"`) {
		t.Errorf("directory must not use TechArticle or ProfilePage JSON-LD")
	}

	for _, want := range []string{"Writing", "Projects", "Talks", "Test Project", "Test Talk", "Base bio about testing."} {
		if !strings.Contains(enProfile, want) {
			t.Errorf("en profile missing %q", want)
		}
	}
	for _, want := range []string{"테스트 인물", "테스트 소개입니다."} {
		if !strings.Contains(koProfile, want) {
			t.Errorf("ko profile missing localized %q", want)
		}
	}

	for _, want := range []string{"/blog/posts/post-at", "/blog/posts/post-name", "/blog/posts/post-alias"} {
		if !strings.Contains(enProfile, want) {
			t.Errorf("en profile writing missing link %q", want)
		}
	}
	if !strings.Contains(koProfile, "/ko/blog/posts/post-at") {
		t.Errorf("ko profile writing missing ko link for translated post")
	}
	if strings.Contains(koProfile, "/ko/blog/posts/post-name") || !strings.Contains(koProfile, "/blog/posts/post-name") {
		t.Errorf("ko profile writing must fall back to the original path for an untranslated post")
	}
	for _, forbidden := range []string{"Secret Draft", "비밀 글", "Other Post"} {
		if strings.Contains(enProfile, forbidden) || strings.Contains(koProfile, forbidden) {
			t.Errorf("member page must not contain %q", forbidden)
		}
	}

	alphaIdx := strings.Index(enDir, "/members/alpha/")
	zetaIdx := strings.Index(enDir, "/members/tester/")
	if alphaIdx < 0 || zetaIdx < 0 || alphaIdx > zetaIdx {
		t.Errorf("expected directory sorted by handle, alpha at %d tester at %d", alphaIdx, zetaIdx)
	}
}

func TestGenerateMembersRejectsMissingNameBeforePublication(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "dist")
	writeTestProfile(t, root, "tester", `{"bio": "Bio without a name."}`)

	if err := generateMembers(testMemberPosts(), os.DirFS(root), outDir, "https://gosuda.org"); err == nil {
		t.Fatal("expected generateMembers to reject a profile without a name")
	}

	if _, err := os.Stat(filepath.Join(outDir, "members", "tester", "index.html")); !os.IsNotExist(err) {
		t.Fatalf("expected no published profile page for missing-name profile, got err=%v", err)
	}
}

func TestGenerateMembersRejectsInvalidProfile(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "dist")
	writeTestProfile(t, root, "tester", `{"name": "Test Person", "bio": "Bio.", "links": [{"label": "Site", "url": "http://example.com"}]}`)

	if err := generateMembers(testMemberPosts(), os.DirFS(root), outDir, "https://gosuda.org"); err == nil {
		t.Fatal("expected generateMembers to reject an http link profile")
	}
}

func TestMemberJSONLDShapes(t *testing.T) {
	directory := (&layout.Metadata{
		Language:          "en",
		Title:             "GoSuda | Members",
		Description:       "Members.",
		URL:               "https://gosuda.org/members/",
		Canonical:         "https://gosuda.org/members/",
		BaseURL:           "https://gosuda.org",
		IsMemberDirectory: true,
	}).JSONLD()
	if !strings.Contains(directory, `"CollectionPage"`) || strings.Contains(directory, `"TechArticle"`) {
		t.Fatalf("directory JSON-LD = %s", directory)
	}

	profile := (&layout.Metadata{
		Language:     "en",
		Title:        "Test Person | GoSuda",
		Description:  "Base bio.",
		Author:       "Test Person",
		URL:          "https://gosuda.org/members/tester/",
		Canonical:    "https://gosuda.org/members/tester/",
		BaseURL:      "https://gosuda.org",
		MemberHandle: "tester",
	}).JSONLD()
	for _, want := range []string{`"ProfilePage"`, `"Person"`, `"mainEntity"`, "Test Person"} {
		if !strings.Contains(profile, want) {
			t.Fatalf("profile JSON-LD missing %s: %s", want, profile)
		}
	}
	if strings.Contains(profile, `"TechArticle"`) {
		t.Fatalf("profile JSON-LD must not be TechArticle: %s", profile)
	}
}
