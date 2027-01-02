package types

import (
	"path/filepath"
	"strings"
	"unicode"
)

const (
	CategoryOpenSource = "opensource"
	CategoryGo         = "go"
	CategoryMembers    = "members"
)

type Category struct {
	Slug  string
	Label string
}

// Categories defines the display order of the top-level blog categories.
var Categories = []Category{
	{Slug: CategoryOpenSource, Label: "Open Source"},
	{Slug: CategoryGo, Label: "Go"},
	{Slug: CategoryMembers, Label: "Members"},
}

// CategoryLabel returns the display label for a top-level category slug.
func CategoryLabel(slug string) string {
	for _, c := range Categories {
		if c.Slug == slug {
			return c.Label
		}
	}
	return ""
}

// legacyCategoryByStem maps existing markdown filenames (without extension) whose
// legacy topic category cannot be inferred purely from go_package or legacy slug.
// Keeping this mapping in Go avoids rewriting existing frontmatter hashes.
var legacyCategoryByStem = map[string]string{
	// Open Source introductions & contributions
	"cas-native-monorepo-architecture": CategoryOpenSource,
	"cilium-pr-37747":                  CategoryOpenSource,
	"embedded-database":                CategoryOpenSource,
	"embedded-nats":                    CategoryOpenSource,

	// Go language, runtime, stdlib, tooling & ecosystem guides
	"central-http-error":                 CategoryGo,
	"fips140-and-golang":                 CategoryGo,
	"go-compile-time-variable-injection": CategoryGo,
	"go-for-ai":                          CategoryGo,
	"go-if-statement-analysis":           CategoryGo,
	"go-on-dotnet-aspire":                CategoryGo,
	"go-syscall-is-a-brilliant-replacement-of-low-level-io": CategoryGo,
	"go-tk-helloworld":           CategoryGo,
	"go-tk-imageviewer":          CategoryGo,
	"go-with-openapi":            CategoryGo,
	"green-tea-gc":               CategoryGo,
	"introduce-pqc":              CategoryGo,
	"managed-languages-intro":    CategoryGo,
	"modern-language-for-ai-era": CategoryGo,
}

// ResolveCategory maps a post's metadata and source path to one of the three
// top-level categories: "opensource", "go", or "members".
func ResolveCategory(filePath, rawCategory, goPackage string) string {
	raw := strings.ToLower(strings.TrimSpace(rawCategory))
	switch raw {
	case CategoryOpenSource, "open-source", "oss":
		return CategoryOpenSource
	case CategoryGo, "golang":
		return CategoryGo
	case CategoryMembers, "member":
		return CategoryMembers
	}

	if strings.TrimSpace(goPackage) != "" || isPackagesPath(filePath) {
		return CategoryOpenSource
	}

	stem := strings.ToLower(strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath)))
	if cat, ok := legacyCategoryByStem[stem]; ok {
		return cat
	}

	switch raw {
	case "release", "language", "concurrency":
		return CategoryGo
	default:
		return CategoryMembers
	}
}

func isPackagesPath(filePath string) bool {
	if filePath == "" {
		return false
	}
	slash := filepath.ToSlash(strings.ToLower(filePath))
	return strings.HasPrefix(slash, "packages/") || strings.Contains(slash, "/packages/")
}

// defaultAuthorAliases maps lowercased, whitespace-normalized author names to
// a single canonical member display name even before a profile.json exists.
var defaultAuthorAliases = map[string]string{
	"gosunuts":        "gosunuts",
	"rabbit princess": "gosunuts",
	"lemon mint":      "Lemon Mint",
	"lemonmint":       "Lemon Mint",
	"yunjin lee":      "Yunjin Lee",
	"lee yunjin":      "Yunjin Lee",
}

func normalizeAuthorKey(raw string) string {
	return strings.ToLower(strings.Join(strings.Fields(raw), " "))
}

func slugifyMemberName(name string) string {
	if name == "" {
		return ""
	}
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "index" {
		return "member-index"
	}
	return slug
}

// CanonicalAuthor normalizes known author aliases into a single canonical display name.
// Unknown authors are returned trimmed as-is so new contributors appear automatically.
func CanonicalAuthor(raw string) string {
	name, _ := defaultAuthorDir.Resolve(raw)
	return name
}

// MemberSlug returns a stable URL-safe slug for a canonicalized member name.
func MemberSlug(author string) string {
	_, slug := defaultAuthorDir.Resolve(author)
	return slug
}

// MembersDirectoryPath returns the localized URL path for the member directory.
// Unsupported/legacy languages fall back to the English directory "/members/".
func MembersDirectoryPath(lang Lang) string {
	if lang == "" || lang == LangEnglish || !IsSupportedLanguage(lang) {
		return "/members/"
	}
	return "/" + lang + "/members/"
}

// MemberSpacePath returns the localized URL path for a member's space page.
func MemberSpacePath(lang Lang, memberSlug string) string {
	if memberSlug == "" {
		if lang == "" || lang == LangEnglish {
			return "/"
		}
		return "/" + lang + "/"
	}
	if lang == "" || lang == LangEnglish {
		return "/members/" + memberSlug
	}
	return "/" + lang + "/members/" + memberSlug
}

// CategoryFilterURL returns the localized home page URL pre-filtered to a category.
func CategoryFilterURL(homeURL, categorySlug string) string {
	if homeURL == "" {
		homeURL = "/"
	}
	if categorySlug == "" {
		return homeURL + "#posts"
	}
	return homeURL + "?category=" + categorySlug + "#posts"
}
