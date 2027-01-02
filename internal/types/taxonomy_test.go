package types

import "testing"

func TestResolveCategory(t *testing.T) {
	tests := []struct {
		name     string
		filePath string
		rawCat   string
		goPkg    string
		want     string
	}{
		// Explicit top-level categories always take precedence
		{name: "explicit opensource", filePath: "root/blog/my-oss.md", rawCat: "opensource", want: CategoryOpenSource},
		{name: "explicit open-source alias", filePath: "root/blog/my-oss.md", rawCat: "Open-Source", want: CategoryOpenSource},
		{name: "explicit go", filePath: "root/blog/my-go.md", rawCat: "go", want: CategoryGo},
		{name: "explicit golang alias", filePath: "root/blog/my-go.md", rawCat: "golang", want: CategoryGo},
		{name: "explicit members", filePath: "root/blog/my-note.md", rawCat: "members", want: CategoryMembers},
		{name: "explicit members overrides go_package", filePath: "root/blog/note.md", rawCat: "members", goPkg: "gosuda.org/foo", want: CategoryMembers},

		// Packages & go_package default to opensource
		{name: "package directory", filePath: "root/packages/portal.md", rawCat: "network", want: CategoryOpenSource},
		{name: "gvx blog with go_package", filePath: "root/blog/run-docker-without-root-or-userns-gvx.md", rawCat: "ops", goPkg: "z.gfire.dev/gvx", want: CategoryOpenSource},

		// Existing legacy blog posts
		{name: "cilium contribution", filePath: "root/blog/cilium-pr-37747.md", rawCat: "network", want: CategoryOpenSource},
		{name: "cas monorepo", filePath: "root/blog/cas-native-monorepo-architecture.md", rawCat: "lowlevel", want: CategoryOpenSource},
		{name: "embedded db", filePath: "root/blog/embedded-database.md", rawCat: "database", want: CategoryOpenSource},
		{name: "embedded nats", filePath: "root/blog/embedded-nats.md", rawCat: "network", want: CategoryOpenSource},
		{name: "go release", filePath: "root/blog/whats-new-in-go1.27.md", rawCat: "release", want: CategoryGo},
		{name: "go concurrency", filePath: "root/blog/goroutine-basic.md", rawCat: "concurrency", want: CategoryGo},
		{name: "go language", filePath: "root/blog/eface.md", rawCat: "language", want: CategoryGo},
		{name: "green tea gc", filePath: "root/blog/green-tea-gc.md", rawCat: "lowlevel", want: CategoryGo},
		{name: "fips140", filePath: "root/blog/fips140-and-golang.md", rawCat: "security", want: CategoryGo},
		{name: "member ai essay", filePath: "root/blog/ai-native-development.md", rawCat: "ai", want: CategoryMembers},
		{name: "member politics essay", filePath: "root/blog/politics-and-computer-science.md", rawCat: "ai", want: CategoryMembers},
		{name: "member csharp mcp", filePath: "root/blog/mcp_with_csharp.md", rawCat: "ai", want: CategoryMembers},
		{name: "new blog post without category", filePath: "root/blog/brand-new-note.md", rawCat: "", want: CategoryMembers},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveCategory(tc.filePath, tc.rawCat, tc.goPkg)
			if got != tc.want {
				t.Fatalf("ResolveCategory(%q, %q, %q) = %q, want %q", tc.filePath, tc.rawCat, tc.goPkg, got, tc.want)
			}
		})
	}
}

func TestCanonicalAuthorAndMemberSlug(t *testing.T) {
	tests := []struct {
		raw      string
		wantName string
		wantSlug string
	}{
		{raw: "gosunuts", wantName: "gosunuts", wantSlug: "gosunuts"},
		{raw: "Gosunuts", wantName: "gosunuts", wantSlug: "gosunuts"},
		{raw: "Rabbit Princess", wantName: "gosunuts", wantSlug: "gosunuts"},
		{raw: "  rabbit   princess ", wantName: "gosunuts", wantSlug: "gosunuts"},
		{raw: "Lemon Mint", wantName: "Lemon Mint", wantSlug: "lemon-mint"},
		{raw: "lemonmint", wantName: "Lemon Mint", wantSlug: "lemon-mint"},
		{raw: "Yunjin Lee", wantName: "Yunjin Lee", wantSlug: "yunjin-lee"},
		{raw: "Lee Yunjin", wantName: "Yunjin Lee", wantSlug: "yunjin-lee"},
		{raw: "snowmerak", wantName: "snowmerak", wantSlug: "snowmerak"},
		{raw: "wHoIsDReAmer", wantName: "wHoIsDReAmer", wantSlug: "whoisdreamer"},
		{raw: "Future Contributor", wantName: "Future Contributor", wantSlug: "future-contributor"},
	}

	for _, tc := range tests {
		if got := CanonicalAuthor(tc.raw); got != tc.wantName {
			t.Errorf("CanonicalAuthor(%q) = %q, want %q", tc.raw, got, tc.wantName)
		}
		if got := MemberSlug(tc.raw); got != tc.wantSlug {
			t.Errorf("MemberSlug(%q) = %q, want %q", tc.raw, got, tc.wantSlug)
		}
	}
}

func TestMemberSpacePathAndCategoryFilterURL(t *testing.T) {
	if got := MembersDirectoryPath(LangEnglish); got != "/members/" {
		t.Errorf("MembersDirectoryPath(en) = %q, want /members/", got)
	}
	if got := MembersDirectoryPath(LangKorean); got != "/ko/members/" {
		t.Errorf("MembersDirectoryPath(ko) = %q, want /ko/members/", got)
	}
	if got := MembersDirectoryPath(LangDutch); got != "/members/" {
		t.Errorf("MembersDirectoryPath(nl) = %q, want /members/", got)
	}
	if got := MemberSpacePath(LangEnglish, "gosunuts"); got != "/members/gosunuts" {
		t.Errorf("MemberSpacePath(en) = %q, want /members/gosunuts", got)
	}
	if got := MemberSpacePath(LangKorean, "lemon-mint"); got != "/ko/members/lemon-mint" {
		t.Errorf("MemberSpacePath(ko) = %q, want /ko/members/lemon-mint", got)
	}
	if got := CategoryFilterURL("/ko/", CategoryGo); got != "/ko/?category=go#posts" {
		t.Errorf("CategoryFilterURL(ko, go) = %q, want /ko/?category=go#posts", got)
	}
}
