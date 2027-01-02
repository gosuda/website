package layout

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"gosuda.org/website/internal/types"
)

func expectedMembersURL(lang string) string {
	if lang == "" || lang == types.LangEnglish || !types.IsSupportedLanguage(lang) {
		return "/members/"
	}
	return "/" + lang + "/members/"
}

func TestMembersURL(t *testing.T) {
	t.Parallel()

	var nilMetadata *Metadata
	if got := nilMetadata.MembersURL(); got != "/members/" {
		t.Errorf("nil Metadata MembersURL = %q, want /members/", got)
	}

	cases := []string{"", types.LangEnglish}
	cases = append(cases, types.SupportedLanguages...)
	cases = append(cases, types.LegacyLanguages...)
	for _, lang := range cases {
		m := &Metadata{Language: lang}
		if got, want := m.MembersURL(), expectedMembersURL(lang); got != want {
			t.Errorf("Language %q: MembersURL = %q, want %q", lang, got, want)
		}
	}
}

func TestHeaderMembersLink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		metadata   *Metadata
		wantHref   string
		wantActive bool
	}{
		{
			name:     "english ordinary article",
			metadata: &Metadata{Language: types.LangEnglish},
			wantHref: "/members/",
		},
		{
			name:     "supported locale ordinary article",
			metadata: &Metadata{Language: types.LangKorean},
			wantHref: "/ko/members/",
		},
		{
			name:     "german ordinary article",
			metadata: &Metadata{Language: types.LangGerman},
			wantHref: "/de/members/",
		},
		{
			name:     "legacy dutch ordinary article",
			metadata: &Metadata{Language: types.LangDutch},
			wantHref: "/members/",
		},
		{
			name:       "supported member directory",
			metadata:   &Metadata{Language: types.LangKorean, IsMemberDirectory: true},
			wantHref:   "/ko/members/",
			wantActive: true,
		},
		{
			name:       "english member profile",
			metadata:   &Metadata{Language: types.LangEnglish, MemberHandle: "alice"},
			wantHref:   "/members/",
			wantActive: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			if err := Header(tt.metadata).Render(context.Background(), &buf); err != nil {
				t.Fatalf("render Header: %v", err)
			}
			html := buf.String()
			wantLink := `href="` + tt.wantHref + `"`
			if !strings.Contains(html, wantLink) {
				t.Errorf("Header for language %q does not link Members to %q:\n%s", tt.metadata.Language, tt.wantHref, html)
			}
			if gotActive := strings.Contains(html, `aria-current="page"`); gotActive != tt.wantActive {
				t.Errorf("Header for language %q: Members aria-current = %t, want %t:\n%s", tt.metadata.Language, gotActive, tt.wantActive, html)
			}
			for _, lang := range types.LegacyLanguages {
				if strings.Contains(html, `href="/`+lang+`/members/"`) {
					t.Errorf("Header for language %q links to absent legacy directory /%s/members/:\n%s", tt.metadata.Language, lang, html)
				}
			}
		})
	}
}
