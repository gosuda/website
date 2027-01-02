package types

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Profile is an optional member-maintained profile loaded from
// root/members/<slug>/profile.json. Slug is derived from the directory name.
type Profile struct {
	Slug   string `json:"-"`
	Name   string `json:"name"`
	Bio    string `json:"bio"`
	Avatar string `json:"avatar"`

	Links        []MemberLink                 `json:"links"`
	Projects     []MemberProject              `json:"projects"`
	Talks        []MemberTalk                 `json:"talks"`
	Authors      []string                     `json:"authors"`
	Translations map[string]MemberTranslation `json:"translations"`
}

// MemberLink is an external profile or contact link.
type MemberLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// MemberProject is a curated project entry on a member profile.
type MemberProject struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Role        string `json:"role"`
}

// MemberTalk is a talk, workshop, or conference appearance.
type MemberTalk struct {
	Title string `json:"title"`
	Event string `json:"event"`
	Date  string `json:"date"`
	URL   string `json:"url"`
}

// MemberTranslation holds optional localized Name and Bio overrides keyed by
// an active site language code (SupportedLanguages).
type MemberTranslation struct {
	Name string `json:"name"`
	Bio  string `json:"bio"`
}

// ValidProfileSlug reports whether slug is a valid, non-reserved directory name
// for root/members/<slug>/profile.json (lowercase ASCII kebab-case, 1..64 chars).
func ValidProfileSlug(slug string) bool {
	if len(slug) == 0 || len(slug) > 64 || isReservedMemberSlug(slug) {
		return false
	}
	prevDash := true
	for i := range len(slug) {
		c := slug[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9'):
			prevDash = false
		case c == '-' && !prevDash && i+1 < len(slug):
			prevDash = true
		default:
			return false
		}
	}
	return !prevDash
}

func isReservedMemberSlug(slug string) bool {
	s := strings.ToLower(strings.TrimSpace(slug))
	return s == "index" || strings.HasSuffix(s, ".html") || strings.HasSuffix(s, ".md") || strings.HasSuffix(s, ".json")
}

// LoadProfiles reads members/*/profile.json from source (rooted at root/).
// A missing members directory returns an empty slice and nil error.
func LoadProfiles(source fs.FS) ([]Profile, error) {
	if source == nil {
		return nil, fmt.Errorf("members: nil source")
	}
	paths, err := fs.Glob(source, "members/*/profile.json")
	if err != nil {
		return nil, fmt.Errorf("members: %w", err)
	}
	profiles := make([]Profile, 0, len(paths))
	for _, path := range paths {
		slug := strings.Split(path, "/")[1]
		if !ValidProfileSlug(slug) {
			return nil, fmt.Errorf("%s: invalid or reserved member slug %q", path, slug)
		}
		data, err := fs.ReadFile(source, path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		p, err := decodeProfile(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		p.Slug = slug
		if err := normalizeAndValidateProfile(&p); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		profiles = append(profiles, p)
	}
	slices.SortFunc(profiles, func(a, b Profile) int {
		return cmp.Compare(a.Slug, b.Slug)
	})
	if _, err := NewAuthorDirectory(profiles); err != nil {
		return nil, err
	}
	return profiles, nil
}

func decodeProfile(data []byte) (Profile, error) {
	var p Profile
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return p, fmt.Errorf("profile must be a JSON object")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, err
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return p, fmt.Errorf("unexpected trailing JSON data")
	} else if !errors.Is(err, io.EOF) {
		return p, err
	}
	return p, nil
}

func cleanText(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	for _, r := range s {
		if (r < 0x20 && r != '\n' && r != '\r' && r != '\t') || r == 0x7f {
			return "", fmt.Errorf("%s contains a control character", field)
		}
	}
	return s, nil
}

func normalizeAndValidateProfile(p *Profile) error {
	var err error
	if p.Name, err = cleanText("name", p.Name); err != nil {
		return err
	}
	if p.Name == "" {
		return fmt.Errorf("name must not be empty")
	}
	if p.Bio, err = cleanText("bio", p.Bio); err != nil {
		return err
	}
	if p.Avatar, err = cleanText("avatar", p.Avatar); err != nil {
		return err
	}
	if p.Avatar != "" && !validProfileURL(p.Avatar, false) {
		return fmt.Errorf("avatar must be an https or root-local URL")
	}
	for i := range p.Links {
		l := &p.Links[i]
		if l.Label, err = cleanText("link label", l.Label); err != nil {
			return err
		}
		if l.URL, err = cleanText("link url", l.URL); err != nil {
			return err
		}
		if l.Label == "" || l.URL == "" {
			return fmt.Errorf("link label and url must not be empty")
		}
		if !validProfileURL(l.URL, true) {
			return fmt.Errorf("link %q must be an https, root-local, or mailto URL", l.Label)
		}
	}
	for i := range p.Projects {
		proj := &p.Projects[i]
		if proj.Name, err = cleanText("project name", proj.Name); err != nil {
			return err
		}
		if proj.URL, err = cleanText("project url", proj.URL); err != nil {
			return err
		}
		if proj.Description, err = cleanText("project description", proj.Description); err != nil {
			return err
		}
		if proj.Role, err = cleanText("project role", proj.Role); err != nil {
			return err
		}
		if proj.Name == "" {
			return fmt.Errorf("project name must not be empty")
		}
		if proj.URL != "" && !validProfileURL(proj.URL, false) {
			return fmt.Errorf("project %q url must be an https or root-local URL", proj.Name)
		}
	}
	for i := range p.Talks {
		t := &p.Talks[i]
		if t.Title, err = cleanText("talk title", t.Title); err != nil {
			return err
		}
		if t.Event, err = cleanText("talk event", t.Event); err != nil {
			return err
		}
		if t.Date, err = cleanText("talk date", t.Date); err != nil {
			return err
		}
		if t.URL, err = cleanText("talk url", t.URL); err != nil {
			return err
		}
		if t.Title == "" {
			return fmt.Errorf("talk title must not be empty")
		}
		if t.Date != "" {
			if _, err := time.Parse(time.DateOnly, t.Date); err != nil {
				return fmt.Errorf("talk %q date must be YYYY-MM-DD", t.Title)
			}
		}
		if t.URL != "" && !validProfileURL(t.URL, false) {
			return fmt.Errorf("talk %q url must be an https or root-local URL", t.Title)
		}
	}
	if p.Authors != nil {
		dedup := make([]string, 0, len(p.Authors))
		seen := make(map[string]struct{}, len(p.Authors))
		for _, raw := range p.Authors {
			a, err := cleanText("author", raw)
			if err != nil {
				return err
			}
			k := normalizeAuthorKey(a)
			if k == "" {
				return fmt.Errorf("author alias must not be empty")
			}
			if _, dup := seen[k]; !dup {
				seen[k] = struct{}{}
				dedup = append(dedup, a)
			}
		}
		p.Authors = dedup
	}
	for lang, tr := range p.Translations {
		if !IsSupportedLanguage(lang) {
			return fmt.Errorf("unsupported translation language %q: member profiles support %s", lang, strings.Join(SupportedLanguages, ", "))
		}
		if tr.Name, err = cleanText("translation name", tr.Name); err != nil {
			return err
		}
		if tr.Bio, err = cleanText("translation bio", tr.Bio); err != nil {
			return err
		}
		p.Translations[lang] = tr
	}
	return nil
}

func validProfileURL(raw string, allowMailto bool) bool {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n\\") {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(raw, "/") {
		if strings.HasPrefix(raw, "//") {
			return false
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
			return false
		}
		for seg := range strings.SplitSeq(u.Path, "/") {
			if seg == "." || seg == ".." {
				return false
			}
		}
		return true
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		if u.Opaque != "" || u.Hostname() == "" || u.User != nil {
			return false
		}
		if port := u.Port(); port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1 || n > 65535 {
				return false
			}
		}
		return true
	case "mailto":
		if !allowMailto {
			return false
		}
		addr, _, _ := strings.Cut(u.Opaque, "?")
		decoded, err := url.PathUnescape(addr)
		if err != nil || decoded == "" || strings.ContainsAny(decoded, ",;") {
			return false
		}
		parsed, err := mail.ParseAddress(decoded)
		return err == nil && parsed.Address == decoded && strings.Contains(parsed.Address, "@")
	default:
		return false
	}
}

// Localized returns an isolated copy of Profile with Name and Bio overridden
// by the translation for lang when non-empty.
func (p Profile) Localized(lang Lang) Profile {
	out := p
	out.Links = slices.Clone(p.Links)
	out.Projects = slices.Clone(p.Projects)
	out.Talks = slices.Clone(p.Talks)
	out.Authors = slices.Clone(p.Authors)
	out.Translations = maps.Clone(p.Translations)
	if tr, ok := p.Translations[lang]; ok {
		if tr.Name != "" {
			out.Name = tr.Name
		}
		if tr.Bio != "" {
			out.Bio = tr.Bio
		}
	}
	return out
}

func (p Profile) claimKeys() []string {
	keys := make([]string, 0, 3+len(p.Authors)+len(p.Translations))
	seen := make(map[string]struct{})
	add := func(s string) {
		k := normalizeAuthorKey(s)
		if k == "" {
			return
		}
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}
	add(p.Slug)
	add("@" + p.Slug)
	add(p.Name)
	for _, a := range p.Authors {
		add(a)
	}
	for _, tr := range p.Translations {
		add(tr.Name)
	}
	return keys
}

// AuthorDirectory unifies built-in author aliases with optional profile.json
// author claims so posts and member profiles share one ownership table.
type AuthorDirectory struct {
	ordered  []Profile
	profiles map[string]Profile
	claims   map[string]string
}

var defaultAuthorDir = &AuthorDirectory{}

// DefaultAuthorDirectory returns the zero-profile author resolver backed by
// the built-in GoSuda author aliases.
func DefaultAuthorDirectory() *AuthorDirectory {
	return defaultAuthorDir
}

// LoadAuthorDirectory loads root/members/*/profile.json and builds a unified
// AuthorDirectory.
func LoadAuthorDirectory(source fs.FS) (*AuthorDirectory, error) {
	profiles, err := LoadProfiles(source)
	if err != nil {
		return nil, err
	}
	return NewAuthorDirectory(profiles)
}

// NewAuthorDirectory validates profile slugs and cross-profile author claims,
// returning a unified resolver over profiles and built-in aliases.
func NewAuthorDirectory(profiles []Profile) (*AuthorDirectory, error) {
	dir := &AuthorDirectory{
		ordered:  make([]Profile, 0, len(profiles)),
		profiles: make(map[string]Profile, len(profiles)),
		claims:   make(map[string]string, len(profiles)*4),
	}
	for _, p := range profiles {
		if !ValidProfileSlug(p.Slug) {
			return nil, fmt.Errorf("invalid or reserved member slug %q", p.Slug)
		}
		if _, dup := dir.profiles[p.Slug]; dup {
			return nil, fmt.Errorf("duplicate member profile slug %q", p.Slug)
		}
		dir.ordered = append(dir.ordered, p)
		dir.profiles[p.Slug] = p
		for _, k := range p.claimKeys() {
			if other, dup := dir.claims[k]; dup && other != p.Slug {
				return nil, fmt.Errorf("author %q is claimed by both %q and %q", k, other, p.Slug)
			}
			dir.claims[k] = p.Slug
		}
	}
	slices.SortFunc(dir.ordered, func(a, b Profile) int {
		return cmp.Compare(a.Slug, b.Slug)
	})
	return dir, nil
}

// Profiles returns a copy of the loaded member profiles sorted by Slug.
func (d *AuthorDirectory) Profiles() []Profile {
	if d == nil || len(d.ordered) == 0 {
		return nil
	}
	out := make([]Profile, len(d.ordered))
	for i, p := range d.ordered {
		out[i] = p.Localized("")
	}
	return out
}

// Profile looks up a member profile by slug, returning a localized copy when lang is non-empty.
func (d *AuthorDirectory) Profile(slug string, lang Lang) (Profile, bool) {
	if d == nil {
		return Profile{}, false
	}
	p, ok := d.profiles[slug]
	if !ok {
		return Profile{}, false
	}
	return p.Localized(lang), true
}

// Resolve maps a raw frontmatter author string to its canonical display name and member slug.
func (d *AuthorDirectory) Resolve(raw string) (canonicalName, slug string) {
	return d.ResolveForLang(raw, "")
}

// ResolveForLang maps a raw frontmatter author string to its localized display
// name (when matched to a profile with a translation for lang) and member slug.
func (d *AuthorDirectory) ResolveForLang(raw string, lang Lang) (displayName, slug string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ""
	}
	key := normalizeAuthorKey(trimmed)
	if d != nil {
		if matchedSlug, ok := d.claims[key]; ok {
			p := d.profiles[matchedSlug].Localized(lang)
			return p.Name, p.Slug
		}
	}
	canonical := trimmed
	if aliased, ok := defaultAuthorAliases[key]; ok {
		canonical = aliased
		if d != nil {
			if matchedSlug, ok := d.claims[normalizeAuthorKey(canonical)]; ok {
				p := d.profiles[matchedSlug].Localized(lang)
				return p.Name, p.Slug
			}
		}
	}
	slug = slugifyMemberName(canonical)
	if d != nil {
		if p, ok := d.profiles[slug]; ok {
			loc := p.Localized(lang)
			return loc.Name, loc.Slug
		}
	}
	return canonical, slug
}
