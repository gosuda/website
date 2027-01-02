package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gosuda.org/website/internal/types"
	"gosuda.org/website/view"
	"gosuda.org/website/view/home"
	"gosuda.org/website/view/layout"
)

func TestAllRootMarkdownFilesValid(t *testing.T) {
	list, err := generateFileList(rootDir)
	if err != nil {
		t.Fatalf("failed to generate file list: %v", err)
	}

	count := 0
	for _, path := range list {
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".md" && ext != ".markdown" {
			continue
		}
		count++

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read %s: %v", path, err)
		}
		data = []byte(strings.ReplaceAll(string(data), "\r\n", "\n"))

		doc, err := parseMarkdown(path, data)
		if err != nil {
			t.Errorf("failed to parse %s: %v", path, err)
			continue
		}
		if doc.Metadata.Title == "" {
			t.Errorf("%s has empty metadata Title", path)
		}
		if !doc.Metadata.NoTranslate && doc.Metadata.Description == "" {
			t.Errorf("%s has empty metadata Description", path)
		}
	}

	if count == 0 {
		t.Fatal("expected markdown files in rootDir, found 0")
	}
}

func TestCheckRetranslateTargets(t *testing.T) {
	tmpDir := t.TempDir()

	writeMD := func(name, id, title, body string, noTranslate bool) string {
		p := filepath.Join(tmpDir, name)
		noTransStr := ""
		if noTranslate {
			noTransStr = "no_translate: true\n"
		}
		content := "---\n" +
			"id: " + id + "\n" +
			"author: tester\n" +
			"title: " + title + "\n" +
			"description: test description\n" +
			"language: en\n" +
			"date: 2025-01-01T00:00:00Z\n" +
			"path: /blog/posts/" + id + "\n" +
			noTransStr +
			"---\n\n" + body + "\n"
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
		return p
	}

	// 1. Unchanged post with all languages translated
	p1 := writeMD("unchanged.md", "id-unchanged", "Unchanged Title", "Hello world.", false)
	data1, _ := os.ReadFile(p1)
	doc1, err := parseMarkdown(p1, data1)
	if err != nil {
		t.Fatalf("parse p1: %v", err)
	}
	if err := normalizeDocumentForHash(doc1); err != nil {
		t.Fatalf("normalize p1: %v", err)
	}
	allTranslated := make(map[string]*types.Document)
	for _, lang := range types.SupportedLanguages {
		allTranslated[string(lang)] = doc1
	}

	// 2. Modified post (hash changed)
	_ = writeMD("modified.md", "id-modified", "Modified Title", "Updated body.", false)

	// 3. New post (not in DataStore)
	_ = writeMD("new.md", "id-new", "New Title", "Brand new post.", false)

	// 4. NoTranslate post (should be ignored)
	_ = writeMD("notranslate.md", "id-notranslate", "No Translate", "Skip me.", true)

	ds := &DataStore{
		Posts: map[string]*types.Post{
			"id-unchanged": {
				ID:         "id-unchanged",
				FilePath:   p1,
				Path:       doc1.Metadata.Path,
				Hash:       doc1.Hash(),
				CreatedAt:  time.Now(),
				UpdatedAt:  time.Now(),
				Main:       doc1,
				Translated: allTranslated,
			},
			"id-modified": {
				ID:         "id-modified",
				FilePath:   filepath.Join(tmpDir, "modified.md"),
				Path:       "/blog/posts/id-modified",
				Hash:       "old-stale-hash",
				CreatedAt:  time.Now(),
				UpdatedAt:  time.Now(),
				Main:       doc1,
				Translated: allTranslated,
			},
		},
	}

	targets, err := checkRetranslateTargets(ds, tmpDir)
	if err != nil {
		t.Fatalf("checkRetranslateTargets failed: %v", err)
	}

	if len(targets) != 2 {
		t.Fatalf("expected 2 retranslate targets, got %d: %+v", len(targets), targets)
	}

	reasons := map[string]string{}
	for _, target := range targets {
		reasons[target.ID] = target.Reason
	}
	if reasons["id-modified"] != "hash_changed" {
		t.Errorf("expected id-modified reason=hash_changed, got %q", reasons["id-modified"])
	}
	if reasons["id-new"] != "new_post" {
		t.Errorf("expected id-new reason=new_post, got %q", reasons["id-new"])
	}
}

func TestInjectOpenRouterCacheControl(t *testing.T) {
	reqBody := `{
		"model": "anthropic/claude-haiku-5.5",
		"messages": [
			{"role": "system", "content": "Static system instruction"},
			{"role": "user", "content": [
				{"type": "text", "text": "INPUT_TEXT:\nStatic source content"},
				{"type": "text", "text": "TARGET_LANGUAGE: Korean"}
			]}
		]
	}`

	updated, ok := injectOpenRouterCacheControl([]byte(reqBody))
	if !ok {
		t.Fatal("expected injectOpenRouterCacheControl to return true")
	}

	var parsed map[string]any
	if err := json.Unmarshal(updated, &parsed); err != nil {
		t.Fatalf("unmarshal updated: %v", err)
	}

	msgs := parsed["messages"].([]any)
	sysContent := msgs[0].(map[string]any)["content"].([]any)
	sysBlock := sysContent[0].(map[string]any)
	if sysBlock["cache_control"] == nil {
		t.Error("expected cache_control on system block")
	}

	userContent := msgs[1].(map[string]any)["content"].([]any)
	firstUserBlock := userContent[0].(map[string]any)
	secondUserBlock := userContent[1].(map[string]any)
	if firstUserBlock["cache_control"] == nil {
		t.Error("expected cache_control on first user content block (source text)")
	}
	if secondUserBlock["cache_control"] != nil {
		t.Error("did not expect cache_control on dynamic second user content block")
	}
}

func TestFormatLLMsTxtAndFooterLinks(t *testing.T) {
	enDoc := &types.Document{
		Metadata: types.Metadata{
			ID:          "post-1",
			Title:       "Test Blog Post",
			Description: "A detailed blog post.",
			Language:    "en",
			Date:        time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
			Path:        "/blog/posts/test-blog-post",
		},
		Markdown: "# Test Blog Post\n\nHello GEO world.",
	}
	zhDoc := &types.Document{
		Metadata: types.Metadata{
			ID:          "post-1",
			Title:       "测试博客文章",
			Description: "一篇详细的博客文章。",
			Language:    "zh",
			Date:        time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
			Path:        "/blog/posts/test-blog-post",
		},
		Markdown: "# 测试博客文章\n\n你好 GEO 世界。",
	}
	pkgDoc := &types.Document{
		Metadata: types.Metadata{
			ID:          "pkg-1",
			Title:       "Randflake ID",
			Description: "Distributed 64-bit ID generator.",
			Language:    "en",
			Date:        time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			Path:        "/randflake",
			GoPackage:   "gosuda.org/randflake",
			GoRepoURL:   "https://github.com/gosuda/randflake.git",
		},
		Markdown: "# Randflake ID\n\nPackage docs.",
	}

	posts := []*types.Post{
		{
			ID:   "post-1",
			Path: "/blog/posts/test-blog-post",
			Main: enDoc,
			Translated: map[string]*types.Document{
				"en": enDoc,
				"zh": zhDoc,
			},
		},
		{
			ID:   "pkg-1",
			Path: "/randflake",
			Main: pkgDoc,
			Translated: map[string]*types.Document{
				"en": pkgDoc,
			},
		},
	}

	llmsEn := formatLLMsTxtForLang(posts, "en")
	if !strings.Contains(llmsEn, "[Randflake ID](https://gosuda.org/randflake) ([Markdown](https://gosuda.org/randflake.md))") {
		t.Errorf("expected package markdown link in English llms.txt, got:\n%s", llmsEn)
	}
	if !strings.Contains(llmsEn, "[Test Blog Post](https://gosuda.org/blog/posts/test-blog-post) ([Markdown](https://gosuda.org/blog/posts/test-blog-post.md))") {
		t.Errorf("expected blog post markdown link in English llms.txt, got:\n%s", llmsEn)
	}

	llmsZh := formatLLMsTxtForLang(posts, "zh")
	if !strings.Contains(llmsZh, "[测试博客文章](https://gosuda.org/zh/blog/posts/test-blog-post) ([Markdown](https://gosuda.org/zh/blog/posts/test-blog-post.md))") {
		t.Errorf("expected localized blog post link in Chinese llms.txt, got:\n%s", llmsZh)
	}

	llmsFull := formatLLMsFullTxt(posts)
	if !strings.Contains(llmsFull, "Go-Package: gosuda.org/randflake") || !strings.Contains(llmsFull, "Hello GEO world.") {
		t.Errorf("expected full corpus content in llms-full.txt, got:\n%s", llmsFull)
	}

	meta := &layout.Metadata{
		Language: "en",
		BaseURL:  "https://gosuda.org",
		Alternate: &layout.Alternate{
			Default: "https://gosuda.org/blog/posts/test-blog-post",
			Versions: []layout.KV{
				{Key: "en", Value: "https://gosuda.org/blog/posts/test-blog-post"},
				{Key: "zh", Value: "https://gosuda.org/zh/blog/posts/test-blog-post"},
				{Key: "ko", Value: "https://gosuda.org/ko/blog/posts/test-blog-post"},
			},
		},
	}
	var buf bytes.Buffer
	if err := layout.Footer(meta).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render footer: %v", err)
	}
	rendered := buf.String()
	for _, want := range []string{
		`href="/llms.txt"`,
		`href="/zh/blog/posts/test-blog-post"`,
		`hreflang="zh"`,
		`href="/ko/blog/posts/test-blog-post"`,
		`hreflang="ko"`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("expected footer HTML to contain %q, got:\n%s", want, rendered)
		}
	}

	pkgMeta := &layout.Metadata{
		Language:    "en",
		Title:       "Randflake ID",
		Description: "Distributed 64-bit ID generator.",
		Author:      "Lemon",
		URL:         "https://gosuda.org/randflake",
		Canonical:   "https://gosuda.org/randflake",
		MarkdownURL: "https://gosuda.org/randflake.md",
		BaseURL:     "https://gosuda.org",
		CreatedAt:   time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC),
		GoPackage:   "gosuda.org/randflake",
		GoRepoURL:   "https://github.com/gosuda/randflake.git",
	}
	var headBuf bytes.Buffer
	if err := layout.Head(pkgMeta).Render(context.Background(), &headBuf); err != nil {
		t.Fatalf("render head: %v", err)
	}
	headHTML := headBuf.String()
	for _, want := range []string{
		`<script type="application/ld+json">`,
		`"@type":"TechArticle"`,
		`"@type":"SoftwareSourceCode"`,
		`"codeRepository":"https://github.com/gosuda/randflake.git"`,
		`"programmingLanguage":"Go"`,
		`href="https://gosuda.org/.well-known/agent-card.json"`,
	} {
		if !strings.Contains(headHTML, want) {
			t.Errorf("expected head HTML to contain %q, got:\n%s", want, headHTML)
		}
	}

	agentCardBytes, err := formatAgentCardJSON(posts)
	if err != nil {
		t.Fatalf("formatAgentCardJSON: %v", err)
	}
	agentCardStr := string(agentCardBytes)
	for _, want := range []string{
		`"name": "GoSuda"`,
		`"documentationUrl": "https://gosuda.org/llms.txt"`,
		`"goPackage": "gosuda.org/randflake"`,
		`"markdownUrl": "https://gosuda.org/randflake.md"`,
	} {
		if !strings.Contains(agentCardStr, want) {
			t.Errorf("expected agent-card.json to contain %q, got:\n%s", want, agentCardStr)
		}
	}
}

func TestLanguageReductionAndLegacyPruning(t *testing.T) {
	if len(types.SupportedLanguages) != 11 {
		t.Fatalf("expected 11 active SupportedLanguages, got %d: %v", len(types.SupportedLanguages), types.SupportedLanguages)
	}
	if len(types.LegacyLanguages) != 12 {
		t.Fatalf("expected 12 LegacyLanguages, got %d: %v", len(types.LegacyLanguages), types.LegacyLanguages)
	}
	if len(types.AllLanguages()) != 23 {
		t.Fatalf("expected 23 AllLanguages, got %d", len(types.AllLanguages()))
	}

	tmpDir := t.TempDir()
	postFile := "root/blog/sample.md"
	mainDoc := &types.Document{
		Type:     types.DocumentTypeMarkdown,
		Markdown: "---\nid: sample\ntitle: Sample\nlanguage: en\n---\n\nHello\n",
		Metadata: types.Metadata{ID: "sample", Title: "Sample", Language: "en"},
	}
	koDoc := &types.Document{
		Type:     types.DocumentTypeMarkdown,
		Markdown: "---\nid: sample\ntitle: 샘플\nlanguage: ko\n---\n\n안녕하세요\n",
		Metadata: types.Metadata{ID: "sample", Title: "샘플", Language: "ko"},
	}
	nlDoc := &types.Document{
		Type:     types.DocumentTypeMarkdown,
		Markdown: "---\nid: sample\ntitle: Voorbeeld\nlanguage: nl\n---\n\nHallo\n",
		Metadata: types.Metadata{ID: "sample", Title: "Voorbeeld", Language: "nl"},
	}

	post := &types.Post{
		ID:       "sample",
		FilePath: postFile,
		Main:     mainDoc,
		Translated: map[string]*types.Document{
			"en": mainDoc,
			"ko": koDoc,
			"nl": nlDoc,
		},
	}
	ds := &DataStore{Posts: map[string]*types.Post{"sample": post}}

	exported, err := exportTranslationsToDir(ds, tmpDir)
	if err != nil {
		t.Fatalf("exportTranslationsToDir: %v", err)
	}
	if exported != 2 {
		t.Fatalf("expected 2 exported non-main translations, got %d", exported)
	}

	// Verify one-way sync: manual edit on disk overrides DB.
	koPath := translationFilePath(tmpDir, postFile, "ko")
	editedKo := "---\nid: sample\ntitle: 수동 샘플\nlanguage: ko\n---\n\n수동 번역 본문\n"
	if err := os.WriteFile(koPath, []byte(editedKo), 0644); err != nil {
		t.Fatalf("write edited ko: %v", err)
	}
	updated, err := syncTranslationsFromDir(ds, tmpDir)
	if err != nil {
		t.Fatalf("syncTranslationsFromDir: %v", err)
	}
	if updated != 1 {
		t.Fatalf("expected 1 updated translation from disk, got %d", updated)
	}
	if post.Translated["ko"].Metadata.Title != "수동 샘플" {
		t.Errorf("expected manual title from disk, got %q", post.Translated["ko"].Metadata.Title)
	}

	// Verify legacy pruning removes legacy translations from memory and disk, keeping active & main.
	nlPath := translationFilePath(tmpDir, postFile, "nl")
	if _, err := os.Stat(nlPath); err != nil {
		t.Fatalf("expected nl file to exist before prune: %v", err)
	}
	removed := pruneLegacyTranslations(tmpDir, post)
	if removed != 1 {
		t.Fatalf("expected 1 legacy translation removed, got %d", removed)
	}
	if _, ok := post.Translated["nl"]; ok {
		t.Error("expected nl translation to be deleted from memory")
	}
	if _, err := os.Stat(nlPath); !os.IsNotExist(err) {
		t.Error("expected nl raw file to be deleted from disk")
	}
	if _, ok := post.Translated["ko"]; !ok {
		t.Error("expected active ko translation to be preserved")
	}
	if _, ok := post.Translated["en"]; !ok {
		t.Error("expected main en translation to be preserved")
	}
}

func TestProcessRootMarkdownFilesFailsFast(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.md")
	content := "---\ntitle: \"unterminated\n---\n\nbody\n"
	if err := os.WriteFile(bad, []byte(content), 0644); err != nil {
		t.Fatalf("write malformed post: %v", err)
	}
	gc := &GenerationContext{
		DataStore: &DataStore{Posts: map[string]*types.Post{}},
		UsedPosts: map[string]struct{}{},
		PathMap:   map[string]string{},
	}
	if err := processRootMarkdownFiles(gc, []string{bad}); err == nil {
		t.Fatal("expected an error for malformed markdown, got nil")
	}
}

func TestDocumentHashIgnoresGeneratedMarkdownHTML(t *testing.T) {
	meta := types.Metadata{
		ID:          "doc-html-test",
		Title:       "Hash Test",
		Description: "desc",
		Language:    "en",
		Date:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Path:        "/blog/posts/hash-test",
	}
	mdOld := &types.Document{
		Type:     types.DocumentTypeMarkdown,
		Markdown: "---\nid: doc-html-test\n---\n\n```go\nfmt.Println(1)\n```\n",
		HTML:     "<pre><code>old highlight</code></pre>",
		Metadata: meta,
	}
	mdNew := &types.Document{
		Type:     types.DocumentTypeMarkdown,
		Markdown: mdOld.Markdown,
		HTML:     "<pre><code class=\"chroma\">new highlight</code></pre>",
		Metadata: meta,
	}
	mdEdited := &types.Document{
		Type:     types.DocumentTypeMarkdown,
		Markdown: "---\nid: doc-html-test\n---\n\n```go\nfmt.Println(2)\n```\n",
		HTML:     mdOld.HTML,
		Metadata: meta,
	}

	if mdOld.Hash() != mdNew.Hash() {
		t.Fatalf("markdown Document.Hash() changed when only generated HTML changed: %s != %s", mdOld.Hash(), mdNew.Hash())
	}
	if mdOld.Hash() == mdEdited.Hash() {
		t.Fatal("markdown Document.Hash() did not change when Markdown content changed")
	}

	htmlA := &types.Document{Type: types.DocumentTypeHTML, HTML: "<p>a</p>", Metadata: meta}
	htmlB := &types.Document{Type: types.DocumentTypeHTML, HTML: "<p>b</p>", Metadata: meta}
	if htmlA.Hash() == htmlB.Hash() {
		t.Fatal("raw HTML Document.Hash() should change when HTML content changes")
	}

	// updatePostAndTranslate should refresh HTML without bumping UpdatedAt when only generated HTML changed.
	origUpdatedAt := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	post := &types.Post{
		ID:        meta.ID,
		Hash:      mdOld.Hash(),
		Main:      mdOld,
		UpdatedAt: origUpdatedAt,
	}
	gc := &GenerationContext{
		DataStore: &DataStore{Posts: map[string]*types.Post{meta.ID: post}},
		UsedPosts: map[string]struct{}{},
		PathMap:   map[string]string{},
	}
	if err := updatePostAndTranslate(gc, mdNew, "root/blog/hash-test.md"); err != nil {
		t.Fatalf("updatePostAndTranslate: %v", err)
	}
	if post.Hash != mdNew.Hash() {
		t.Fatalf("expected post.Hash %s, got %s", mdNew.Hash(), post.Hash)
	}
	if !post.UpdatedAt.Equal(origUpdatedAt) {
		t.Fatalf("expected UpdatedAt to stay unchanged (%v), got %v", origUpdatedAt, post.UpdatedAt)
	}
	if post.Main.HTML != mdNew.HTML {
		t.Fatal("expected post.Main.HTML to be refreshed with newly rendered HTML")
	}
}

func TestRootTaxonomyAndCovers(t *testing.T) {
	list, err := generateFileList(rootDir)
	if err != nil {
		t.Fatalf("failed to generate file list: %v", err)
	}

	categoryCounts := map[string]int{}
	members := map[string]string{}

	for _, path := range list {
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".md" && ext != ".markdown" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		data = []byte(strings.ReplaceAll(string(data), "\r\n", "\n"))
		doc, err := parseMarkdown(path, data)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}

		cat := types.ResolveCategory(path, doc.Metadata.Category, doc.Metadata.GoPackage)
		if types.CategoryLabel(cat) == "" {
			t.Errorf("%s resolved to unknown category %q", path, cat)
		}
		if !doc.Metadata.Hidden {
			categoryCounts[cat]++
			author := types.CanonicalAuthor(doc.Metadata.Author)
			slug := types.MemberSlug(author)
			if slug == "" {
				t.Errorf("%s has empty member slug for author %q", path, doc.Metadata.Author)
			}
			if prev, exists := members[slug]; exists && prev != author {
				t.Errorf("member slug collision %q: %q vs %q", slug, prev, author)
			}
			members[slug] = author
		}

		post := &types.Post{
			FilePath: path,
			Path:     doc.Metadata.Path,
			Main:     doc,
		}
		cover := coverURL(post)
		relCover := strings.TrimPrefix(cover, "/")
		coverPath := filepath.Join(publicDir, filepath.FromSlash(relCover))
		if _, err := os.Stat(coverPath); err != nil {
			t.Errorf("%s cover %q does not exist on disk at %s: %v", path, cover, coverPath, err)
		}
	}

	for _, c := range types.Categories {
		if categoryCounts[c.Slug] == 0 {
			t.Errorf("expected at least 1 visible post in category %q, got 0", c.Slug)
		}
	}
	for _, unexpected := range []string{"rabbit-princess", "lemonmint", "lee-yunjin"} {
		if _, exists := members[unexpected]; exists {
			t.Errorf("alias slug %q was not unified into canonical member", unexpected)
		}
	}
	for _, expected := range []string{"gosunuts", "lemon-mint", "yunjin-lee", "snowmerak", "iwanhae", "prravda", "whoisdreamer", "hamori", "yoonhyunwoo"} {
		if _, exists := members[expected]; !exists {
			t.Errorf("expected canonical member slug %q in visible posts", expected)
		}
	}
}

func TestCategoryAndMemberViews(t *testing.T) {
	gc := &GenerationContext{
		DataStore: &DataStore{
			Posts: map[string]*types.Post{
				"p1": {
					ID:       "p1",
					FilePath: "root/packages/portal.md",
					Path:     "/portal",
					Main: &types.Document{
						Metadata: types.Metadata{
							ID:          "p1",
							Title:       "Portal",
							Description: "Open relay",
							Author:      "Rabbit Princess",
							Language:    "en",
							Date:        time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
							Path:        "/portal",
							GoPackage:   "gosuda.org/portal",
							Category:    "network",
						},
						HTML: "<p>Portal body</p>",
					},
				},
				"p2": {
					ID:       "p2",
					FilePath: "root/blog/eface.md",
					Path:     "/blog/posts/eface",
					Main: &types.Document{
						Metadata: types.Metadata{
							ID:          "p2",
							Title:       "EFace",
							Description: "Go internals",
							Author:      "Gosunuts",
							Language:    "en",
							Date:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
							Path:        "/blog/posts/eface",
							Category:    "go",
						},
						HTML: "<p>EFace body</p>",
					},
				},
				"p3": {
					ID:       "p3",
					FilePath: "root/blog/note.md",
					Path:     "/blog/posts/note",
					Main: &types.Document{
						Metadata: types.Metadata{
							ID:          "p3",
							Title:       "Personal Note",
							Description: "Member essay",
							Author:      "gosunuts",
							Language:    "en",
							Date:        time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC),
							Path:        "/blog/posts/note",
							Category:    "members",
						},
						HTML: "<p>Note body</p>",
					},
				},
			},
		},
	}

	previews, members, byMember := buildPostPreviews(gc, types.LangEnglish)
	if len(previews) != 3 {
		t.Fatalf("expected 3 previews, got %d", len(previews))
	}
	if len(members) != 1 || members[0].Slug != "gosunuts" || members[0].Name != "gosunuts" || members[0].Count != 3 {
		t.Fatalf("expected aliases unified into 1 member gosunuts(3), got %+v", members)
	}

	indexMeta := &layout.Metadata{
		Language: "en",
		Title:    "GoSuda | Home",
		URL:      "https://gosuda.org/",
		BaseURL:  "https://gosuda.org",
		IsIndex:  true,
	}
	var indexBuf bytes.Buffer
	if err := view.IndexPage(indexMeta, home.Stats{Articles: 3, Languages: 23}, previews, members).Render(context.Background(), &indexBuf); err != nil {
		t.Fatalf("render index page: %v", err)
	}
	indexHTML := indexBuf.String()
	for _, want := range []string{
		`data-category="opensource"`,
		`data-category="go"`,
		`data-category="members"`,
		`data-member-filter`,
		`data-member="gosunuts"`,
		`data-member-url="/members/gosunuts"`,
	} {
		if !strings.Contains(indexHTML, want) {
			t.Errorf("index HTML missing %q", want)
		}
	}

	postMeta := &layout.Metadata{
		Language: "en",
		Title:    "EFace",
		Author:   "gosunuts",
		Category: types.CategoryGo,
		URL:      "https://gosuda.org/blog/posts/eface",
		BaseURL:  "https://gosuda.org",
	}
	var postBuf bytes.Buffer
	if err := view.PostPage(postMeta, gc.DataStore.Posts["p2"].Main, "/assets/covers/category-language.webp").Render(context.Background(), &postBuf); err != nil {
		t.Fatalf("render post page: %v", err)
	}
	postHTML := postBuf.String()
	for _, want := range []string{
		`href="/?category=go#posts"`,
		`href="/members/gosunuts"`,
	} {
		if !strings.Contains(postHTML, want) {
			t.Errorf("post HTML missing %q", want)
		}
	}

	memberMeta := &layout.Metadata{
		Language:     "en",
		Title:        "gosunuts | GoSuda",
		Description:  "Articles by gosunuts",
		Author:       "gosunuts",
		URL:          "https://gosuda.org/members/gosunuts",
		BaseURL:      "https://gosuda.org",
		MemberHandle: "gosunuts",
	}
	var memberBuf bytes.Buffer
	if err := view.MemberPage(memberMeta, members[0], members, byMember["gosunuts"]).Render(context.Background(), &memberBuf); err != nil {
		t.Fatalf("render member page: %v", err)
	}
	memberHTML := memberBuf.String()
	for _, want := range []string{
		`"@type":"ProfilePage"`,
		`"@type":"Person"`,
		`"mainEntity"`,
		`href="/members/"`,
		`data-category-filter`,
		`data-category="opensource"`,
		`data-category="go"`,
		`data-category="members"`,
	} {
		if !strings.Contains(memberHTML, want) {
			t.Errorf("member HTML missing %q", want)
		}
	}
}

func TestLegacyMemberNavigation(t *testing.T) {
	for lang, want := range map[string]string{
		"nl": "/members/",
		"en": "/members/",
		"ko": "/ko/members/",
	} {
		meta := &layout.Metadata{Language: lang}
		if got := meta.MembersURL(); got != want {
			t.Errorf("%s MembersURL = %q, want %q", lang, got, want)
		}
	}

	post := &types.Post{
		Path: "/blog/posts/legacy",
		Main: &types.Document{Metadata: types.Metadata{Language: "en", Author: "Rabbit Princess", Path: "/blog/posts/legacy"}},
		Translated: map[string]*types.Document{
			"nl": {Metadata: types.Metadata{Language: "nl", Author: "Rabbit Princess", Path: "/blog/posts/legacy"}},
			"it": nil,
		},
	}
	gc := &GenerationContext{DataStore: &DataStore{Posts: map[string]*types.Post{"p": post}}}
	langs := memberLanguages(gc, "gosunuts")
	for _, wantLang := range append(append([]string{}, types.SupportedLanguages...), "nl") {
		found := false
		for _, l := range langs {
			if l == wantLang {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected memberLanguages to include %q, got %v", wantLang, langs)
		}
	}
	for _, l := range langs {
		if l == "it" {
			t.Fatalf("memberLanguages must not include untranslated legacy language it: %v", langs)
		}
	}
}

func TestCheckedInMemberProfiles(t *testing.T) {
	dir, err := types.LoadAuthorDirectory(os.DirFS(rootDir))
	if err != nil {
		t.Fatalf("invalid checked-in member profiles under %s (members/*/profile.json): %v", rootDir, err)
	}
	t.Logf("loaded %d valid checked-in member profiles", len(dir.Profiles()))
}

func TestUnifiedMemberProfilesAndDirectory(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "dist")

	writeProfile := func(slug, body string) {
		t.Helper()
		dir := filepath.Join(root, "members", slug)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "profile.json"), []byte(body), 0644); err != nil {
			t.Fatalf("write profile %s: %v", slug, err)
		}
	}

	writeProfile("gosunuts", `{
		"name": "Gosunuts",
		"bio": "Core systems builder.",
		"avatar": "/assets/test-avatar.png",
		"links": [
			{"label": "GitHub", "url": "https://github.com/gosunuts"},
			{"label": "Email", "url": "mailto:gosunuts@example.com"}
		],
		"projects": [
			{"name": "Portal", "url": "https://github.com/gosuda/portal", "description": "Zero-trust relay.", "role": "Maintainer"}
		],
		"talks": [
			{"title": "Go Runtime Deep Dive", "event": "GoSuda Meetup", "date": "2025-03-01", "url": "https://example.com/talk"}
		],
		"authors": ["Alt Handle"],
		"translations": {
			"ko": {"name": "고수넛츠", "bio": "코어 시스템 개발자."}
		}
	}`)
	// Zero-post member profile still gets a directory card and profile page.
	writeProfile("new-member", `{"name": "New Member", "bio": "Joining before first post."}`)

	authorDir, err := types.LoadAuthorDirectory(os.DirFS(root))
	if err != nil {
		t.Fatalf("LoadAuthorDirectory: %v", err)
	}

	gc := &GenerationContext{
		AuthorDir: authorDir,
		DataStore: &DataStore{
			Posts: map[string]*types.Post{
				"p-builtin": {
					ID:       "p-builtin",
					FilePath: "root/packages/portal.md",
					Path:     "/portal",
					Main: &types.Document{
						Metadata: types.Metadata{
							ID:          "p-builtin",
							Title:       "Portal Package",
							Description: "Relay package",
							Author:      "Rabbit Princess",
							Language:    "en",
							Date:        time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC),
							Path:        "/portal",
							GoPackage:   "gosuda.org/portal",
						},
					},
					Translated: map[string]*types.Document{
						"ko": {
							Metadata: types.Metadata{
								ID:          "p-builtin",
								Title:       "포털 패키지",
								Description: "릴레이 패키지",
								Author:      "Rabbit Princess",
								Language:    "ko",
								Date:        time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC),
								Path:        "/portal",
							},
						},
					},
				},
				"p-untranslated": {
					ID:       "p-untranslated",
					FilePath: "root/blog/eface.md",
					Path:     "/blog/posts/eface",
					Main: &types.Document{
						Metadata: types.Metadata{
							ID:          "p-untranslated",
							Title:       "EFace Internals",
							Description: "Untranslated Go post",
							Author:      "Alt Handle",
							Language:    "en",
							Date:        time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
							Path:        "/blog/posts/eface",
							Category:    "go",
						},
					},
				},
				"p-auto": {
					ID:       "p-auto",
					FilePath: "root/blog/solo.md",
					Path:     "/blog/posts/solo",
					Main: &types.Document{
						Metadata: types.Metadata{
							ID:          "p-auto",
							Title:       "Post Without Profile",
							Description: "Auto-extracted member",
							Author:      "Solo Author",
							Language:    "en",
							Date:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
							Path:        "/blog/posts/solo",
						},
					},
				},
				"p-hidden": {
					ID:       "p-hidden",
					FilePath: "root/blog/secret.md",
					Path:     "/blog/posts/secret",
					Main: &types.Document{
						Metadata: types.Metadata{
							ID:       "p-hidden",
							Title:    "Secret Draft",
							Author:   "gosunuts",
							Language: "en",
							Date:     time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
							Path:     "/blog/posts/secret",
							Hidden:   true,
						},
					},
				},
			},
		},
	}

	for _, lang := range types.AllLanguages() {
		if err := generateMemberPagesTo(gc, lang, outDir, "https://gosuda.org"); err != nil {
			t.Fatalf("generateMemberPagesTo(%s): %v", lang, err)
		}
	}

	readOut := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(outDir, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(b)
	}

	enDir := readOut(filepath.Join("members", "index.html"))
	koDir := readOut(filepath.Join("ko", "members", "index.html"))
	enGosu := readOut(filepath.Join("members", "gosunuts.html"))
	enGosuPrefixed := readOut(filepath.Join("en", "members", "gosunuts.html"))
	koGosu := readOut(filepath.Join("ko", "members", "gosunuts.html"))
	enNew := readOut(filepath.Join("members", "new-member.html"))
	enSolo := readOut(filepath.Join("members", "solo-author.html"))

	if enGosu != enGosuPrefixed {
		t.Fatal("expected unprefixed and /en/ member page outputs to match")
	}
	if !strings.Contains(enDir, `"CollectionPage"`) || strings.Contains(enDir, `"TechArticle"`) {
		t.Errorf("directory page must use CollectionPage JSON-LD")
	}
	for _, want := range []string{"/members/gosunuts", "/members/solo-author", "/members/new-member", "2 posts", "1 project", "1 talk"} {
		if !strings.Contains(enDir, want) {
			t.Errorf("en directory missing %q", want)
		}
	}
	if !strings.Contains(koDir, "고수넛츠") || !strings.Contains(koDir, "코어 시스템 개발자.") {
		t.Errorf("ko directory missing localized profile name/bio")
	}
	for _, want := range []string{
		`"ProfilePage"`,
		`"Person"`,
		`"image":"https://gosuda.org/assets/test-avatar.png"`,
		"Core systems builder.",
		"Portal Package",
		"EFace Internals",
		`data-category-filter`,
		`data-category="opensource"`,
		`data-category="go"`,
		"Projects",
		"Zero-trust relay.",
		"Talks",
		"Go Runtime Deep Dive",
		`mailto:gosunuts@example.com`,
	} {
		if !strings.Contains(enGosu, want) {
			t.Errorf("en gosunuts page missing %q", want)
		}
	}
	// Korean member page uses /ko/portal for translated post and falls back to /blog/posts/eface for untranslated post.
	if !strings.Contains(koGosu, `href="/ko/portal"`) {
		t.Errorf("ko gosunuts page missing translated post link /ko/portal")
	}
	if strings.Contains(koGosu, `href="/ko/blog/posts/eface"`) || !strings.Contains(koGosu, `href="/blog/posts/eface"`) {
		t.Errorf("ko gosunuts page must fall back to original path /blog/posts/eface for untranslated post")
	}
	if strings.Contains(enGosu, "Secret Draft") || strings.Contains(koGosu, "Secret Draft") {
		t.Errorf("hidden post leaked onto member page")
	}
	if !strings.Contains(enNew, "New Member") || !strings.Contains(enNew, "Joining before first post.") {
		t.Errorf("zero-post profile member page missing expected bio/name")
	}
	if !strings.Contains(enSolo, "Solo Author") || !strings.Contains(enSolo, "Post Without Profile") {
		t.Errorf("auto-extracted post-only member page missing expected content")
	}
}
