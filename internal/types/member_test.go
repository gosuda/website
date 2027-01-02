package types

import (
	"strings"
	"testing"
	"testing/fstest"
)

func fixtureLoadProfiles(t *testing.T, files map[string]string) ([]Profile, error) {
	t.Helper()
	source := make(fstest.MapFS, len(files))
	for name, content := range files {
		source[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return LoadProfiles(source)
}

func TestLoadProfilesAbsentDirectory(t *testing.T) {
	profiles, err := LoadProfiles(fstest.MapFS{})
	if err != nil {
		t.Fatalf("LoadProfiles empty FS: %v", err)
	}
	if len(profiles) != 0 {
		t.Fatalf("expected 0 profiles, got %d", len(profiles))
	}
}

func TestLoadProfilesSortedSlugsAndFields(t *testing.T) {
	profiles, err := fixtureLoadProfiles(t, map[string]string{
		"members/zeta/profile.json":  `{"name":"Zeta"}`,
		"members/alpha/profile.json": `{"name":"Alpha","bio":"Builder.","avatar":"https://example.com/alpha.png","links":[{"label":"GitHub","url":"https://github.com/alpha"}],"projects":[{"name":"Proj","url":"https://example.com/proj","description":"A project.","role":"Author"}],"talks":[{"title":"A Talk","event":"Conf","date":"2025-01-01","url":"https://example.com/talk"}],"authors":["Alpha Dev","alpha dev"],"translations":{"ko":{"name":"알파","bio":"한국어 소개"}}}`,
	})
	if err != nil {
		t.Fatalf("LoadProfiles: %v", err)
	}
	if len(profiles) != 2 || profiles[0].Slug != "alpha" || profiles[1].Slug != "zeta" {
		t.Fatalf("expected sorted slugs [alpha zeta], got %+v", profiles)
	}
	alpha := profiles[0]
	if alpha.Name != "Alpha" || alpha.Bio != "Builder." || alpha.Avatar != "https://example.com/alpha.png" {
		t.Fatalf("unexpected alpha profile: %+v", alpha)
	}
	if len(alpha.Authors) != 1 || alpha.Authors[0] != "Alpha Dev" {
		t.Fatalf("expected deduplicated authors [Alpha Dev], got %v", alpha.Authors)
	}
	if alpha.Translations["ko"].Name != "알파" {
		t.Fatalf("unexpected ko translation: %+v", alpha.Translations)
	}
}

func TestLoadProfilesRejectsInvalidAndReservedSlugs(t *testing.T) {
	for _, badSlug := range []string{
		"index",
		"index.html",
		"alice.html",
		"Alice",
		"bad handle!",
		"-leading",
		"trailing-",
		"double--dash",
		"alice_1",
	} {
		t.Run(badSlug, func(t *testing.T) {
			if ValidProfileSlug(badSlug) {
				t.Fatalf("expected ValidProfileSlug(%q) = false", badSlug)
			}
			_, err := fixtureLoadProfiles(t, map[string]string{
				"members/" + badSlug + "/profile.json": `{"name":"Bad"}`,
			})
			if err == nil {
				t.Fatalf("expected LoadProfiles to reject slug %q", badSlug)
			}
		})
	}
}

func TestLoadProfilesRejectsInvalidContentAndURLs(t *testing.T) {
	valid := `{"name":"Alice","avatar":"/assets/alice.png","links":[{"label":"Email","url":"mailto:alice@example.com"},{"label":"Site","url":"https://example.com/alice"}],"projects":[{"name":"Proj","url":"https://example.com/proj"}],"talks":[{"title":"Talk","url":"/talks/2025/"}]}`
	if _, err := fixtureLoadProfiles(t, map[string]string{"members/alice/profile.json": valid}); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}

	cases := map[string]string{
		"unknown field":             `{"name":"Alice","bogus":1}`,
		"handle field":              `{"handle":"alice","name":"Alice"}`,
		"slug field":                `{"slug":"alice","name":"Alice"}`,
		"trailing data":             `{"name":"Alice"} {"name":"Other"}`,
		"malformed json":            `{"name":`,
		"top level array":           `[{"name":"Alice"}]`,
		"missing name":              `{"bio":"No name."}`,
		"control character in name": `{"name":"Al\u0001ice"}`,
		"empty author alias":        `{"name":"Alice","authors":[""]}`,
		"empty project name":        `{"name":"Alice","projects":[{"url":"https://example.com"}]}`,
		"empty link label":          `{"name":"Alice","links":[{"label":"","url":"https://example.com"}]}`,
		"unsupported translation":   `{"name":"Alice","translations":{"nl":{"name":"Alice NL"}}}`,
		"invalid talk date":         `{"name":"Alice","talks":[{"title":"T","date":"March 2025"}]}`,
		"http link":                 `{"name":"Alice","links":[{"label":"Web","url":"http://example.com"}]}`,
		"javascript avatar":         `{"name":"Alice","avatar":"javascript:alert(1)"}`,
		"protocol relative":         `{"name":"Alice","projects":[{"name":"P","url":"//evil.example/x"}]}`,
		"mailto project":            `{"name":"Alice","projects":[{"name":"P","url":"mailto:a@example.com"}]}`,
		"mailto avatar":             `{"name":"Alice","avatar":"mailto:a@example.com"}`,
		"relative avatar":           `{"name":"Alice","avatar":"avatars/a.png"}`,
		"invalid mailto link":       `{"name":"Alice","links":[{"label":"Mail","url":"mailto:not-an-email"}]}`,
		"dot segment talk":          `{"name":"Alice","talks":[{"title":"T","url":"/a/../b"}]}`,
		"https with userinfo":       `{"name":"Alice","avatar":"https://user:pass@example.com/a.png"}`,
		"data url link":             `{"name":"Alice","links":[{"label":"Data","url":"data:text/plain,hi"}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := fixtureLoadProfiles(t, map[string]string{
				"members/alice/profile.json": body,
			})
			if err == nil {
				t.Fatalf("expected error for %s: %s", name, body)
			}
			if name == "unsupported translation" && !strings.Contains(err.Error(), `"nl"`) {
				t.Fatalf("expected unsupported translation error to mention nl, got %v", err)
			}
		})
	}
}

func TestLoadProfilesRejectsAmbiguousClaims(t *testing.T) {
	cases := map[string]map[string]string{
		"shared alias": {
			"members/alice/profile.json": `{"name":"Alice","authors":["Shared"]}`,
			"members/bob/profile.json":   `{"name":"Bob","authors":["shared"]}`,
		},
		"name collides with slug": {
			"members/alice/profile.json": `{"name":"Alice"}`,
			"members/bob/profile.json":   `{"name":"alice"}`,
		},
		"alias collides with handle mention": {
			"members/alice/profile.json": `{"name":"Alice"}`,
			"members/bob/profile.json":   `{"name":"Bob","authors":["@alice"]}`,
		},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := fixtureLoadProfiles(t, files); err == nil {
				t.Fatalf("expected ambiguous claim error for %s", name)
			}
		})
	}
}

func TestProfileLocalizedFallbackAndIsolation(t *testing.T) {
	p := Profile{
		Slug:  "alice",
		Name:  "Alice",
		Bio:   "English bio",
		Links: []MemberLink{{Label: "Site", URL: "https://example.com"}},
		Translations: map[string]MemberTranslation{
			"en": {Name: "English Override", Bio: "English override bio"},
			"ko": {Name: "앨리스"},
		},
	}
	ko := p.Localized("ko")
	if ko.Name != "앨리스" || ko.Bio != "English bio" {
		t.Fatalf("unexpected ko localized profile: %+v", ko)
	}
	if en := p.Localized(LangEnglish); en.Name != "English Override" || en.Bio != "English override bio" {
		t.Fatalf("unexpected en localized profile: %+v", en)
	}
	if fr := p.Localized(LangFrench); fr.Name != "Alice" || fr.Bio != "English bio" {
		t.Fatalf("unexpected fr fallback profile: %+v", fr)
	}
	ko.Links[0].Label = "Mutated"
	ko.Translations["ko"] = MemberTranslation{Name: "Mutated"}
	if p.Links[0].Label != "Site" || p.Translations["ko"].Name != "앨리스" {
		t.Fatal("Localized must return an isolated copy")
	}
}

func TestAuthorDirectoryUnifiesBuiltinAliasesAndProfiles(t *testing.T) {
	profiles, err := fixtureLoadProfiles(t, map[string]string{
		"members/gosunuts/profile.json":   `{"name":"Gosunuts","translations":{"ko":{"name":"고수넛츠"}}}`,
		"members/tester/profile.json":     `{"name":"Test Person","authors":["Alt Byline"],"translations":{"ko":{"name":"테스트 인물"}}}`,
		"members/yunjin-lee/profile.json": `{"name":"Yunjin Lee"}`,
	})
	if err != nil {
		t.Fatalf("LoadProfiles: %v", err)
	}
	dir, err := NewAuthorDirectory(profiles)
	if err != nil {
		t.Fatalf("NewAuthorDirectory: %v", err)
	}

	tests := []struct {
		raw      string
		lang     Lang
		wantName string
		wantSlug string
	}{
		// Built-in alias ("Rabbit Princess" -> "gosunuts") automatically binds to gosunuts profile without duplicating aliases in JSON
		{raw: "Rabbit Princess", lang: LangEnglish, wantName: "Gosunuts", wantSlug: "gosunuts"},
		{raw: "rabbit princess", lang: LangKorean, wantName: "고수넛츠", wantSlug: "gosunuts"},
		{raw: "Lee Yunjin", lang: LangEnglish, wantName: "Yunjin Lee", wantSlug: "yunjin-lee"},

		// Explicit profile claims: slug, @slug, name, translated name, authors[]
		{raw: "@tester", lang: LangEnglish, wantName: "Test Person", wantSlug: "tester"},
		{raw: "test person", lang: LangKorean, wantName: "테스트 인물", wantSlug: "tester"},
		{raw: "Alt Byline", lang: LangEnglish, wantName: "Test Person", wantSlug: "tester"},
		{raw: "테스트 인물", lang: LangEnglish, wantName: "Test Person", wantSlug: "tester"},

		// Partial name must NOT falsely match "Test Person"
		{raw: "Test Pers", lang: LangEnglish, wantName: "Test Pers", wantSlug: "test-pers"},

		// Built-in alias without a profile still works
		{raw: "lemonmint", lang: LangEnglish, wantName: "Lemon Mint", wantSlug: "lemon-mint"},

		// Reserved slug from raw author cannot collide with directory index.html
		{raw: "Index", lang: LangEnglish, wantName: "Index", wantSlug: "member-index"},
	}

	for _, tc := range tests {
		gotName, gotSlug := dir.ResolveForLang(tc.raw, tc.lang)
		if gotName != tc.wantName || gotSlug != tc.wantSlug {
			t.Errorf("ResolveForLang(%q, %q) = (%q, %q), want (%q, %q)", tc.raw, tc.lang, gotName, gotSlug, tc.wantName, tc.wantSlug)
		}
	}
}
