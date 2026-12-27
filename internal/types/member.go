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
	"net"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Member is a member-maintained public profile. Handle is derived from the
// directory name under members/ and is never stored in profile.json.
type Member struct {
	Handle string `json:"-"`
	Name   string `json:"name"`
	Bio    string `json:"bio"`
	Avatar string `json:"avatar"`

	Links    []MemberLink    `json:"links"`
	Projects []MemberProject `json:"projects"`
	Talks    []MemberTalk    `json:"talks"`

	// Authors lists additional exact author strings (aliases) that posts may
	// use to attribute writing to this member, beyond the handle and name.
	Authors []string `json:"authors"`

	Translations map[string]MemberTranslation `json:"translations"`
}

// MemberLink is an external profile or contact link.
type MemberLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// MemberProject is a curated project entry.
type MemberProject struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Role        string `json:"role"`
}

// MemberTalk is a talk or conference appearance. Date is a display string
// supplied by the member.
type MemberTalk struct {
	Title string `json:"title"`
	Event string `json:"event"`
	Date  string `json:"date"`
	URL   string `json:"url"`
}

// MemberTranslation holds optional localized Name/Bio copies keyed by
// language code. Empty fields fall back to the base values.
type MemberTranslation struct {
	Name string `json:"name"`
	Bio  string `json:"bio"`
}

// MemberArticle is one post attributed to a member, resolved to the emitted
// path for a language variant.
type MemberArticle struct {
	Title       string
	URL         string
	Description string
	Date        time.Time
}

// LoadMembers reads members/*/profile.json from source, which must be an
// fs.FS rooted at the repository root. A missing members directory yields an
// empty collection. Members are sorted by handle, case-insensitively.
// Invalid content is rejected.
func LoadMembers(source fs.FS) ([]Member, error) {
	if source == nil {
		return nil, fmt.Errorf("members: nil source")
	}
	paths, err := fs.Glob(source, "members/*/profile.json")
	if err != nil {
		return nil, fmt.Errorf("members: %w", err)
	}
	members := make([]Member, 0, len(paths))
	for _, path := range paths {
		handle := strings.Split(path, "/")[1]
		if !validHandle(handle) {
			return nil, fmt.Errorf("%s: invalid member handle %q", path, handle)
		}
		data, err := fs.ReadFile(source, path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		m, err := decodeProfile(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		m.Handle = handle
		if err := normalizeAndValidateMember(&m); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		members = append(members, m)
	}
	slices.SortFunc(members, func(a, b Member) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(a.Handle), strings.ToLower(b.Handle)),
			cmp.Compare(a.Handle, b.Handle),
		)
	})
	if err := checkMemberClaims(members); err != nil {
		return nil, err
	}
	return members, nil
}

func decodeProfile(data []byte) (Member, error) {
	var m Member
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return m, fmt.Errorf("profile must be a JSON object")
	}
	if err := checkDuplicateKeys(data); err != nil {
		return m, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, err
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return m, fmt.Errorf("unexpected trailing JSON data")
	} else if !errors.Is(err, io.EOF) {
		return m, err
	}
	return m, nil
}

func checkDuplicateKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	return scanJSONValue(dec)
}

func scanJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := make(map[string]struct{})
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyTok.(string)
			if !ok {
				return fmt.Errorf("invalid object key")
			}
			if _, dup := seen[key]; dup {
				return fmt.Errorf("duplicate key %q", key)
			}
			seen[key] = struct{}{}
			if err := scanJSONValue(dec); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	case '[':
		for dec.More() {
			if err := scanJSONValue(dec); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	default:
		return fmt.Errorf("unexpected delimiter %q", delim)
	}
}

func validHandle(handle string) bool {
	if len(handle) == 0 || len(handle) > 64 {
		return false
	}
	for i := range len(handle) {
		c := handle[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			continue
		}
		return false
	}
	if strings.Contains(handle, "..") {
		return false
	}
	return isAlphanum(handle[0]) && isAlphanum(handle[len(handle)-1])
}

func isAlphanum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func cleanTextField(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	for _, r := range s {
		if (r < 0x20 && r != '\n' && r != '\r' && r != '\t') || r == 0x7f {
			return "", fmt.Errorf("%s contains a control character", field)
		}
	}
	return s, nil
}

func normalizeAndValidateMember(m *Member) error {
	var err error
	if m.Name, err = cleanTextField("name", m.Name); err != nil {
		return err
	}
	if m.Name == "" {
		return fmt.Errorf("name must not be empty")
	}
	if m.Bio, err = cleanTextField("bio", m.Bio); err != nil {
		return err
	}
	if m.Avatar, err = cleanTextField("avatar", m.Avatar); err != nil {
		return err
	}
	if m.Avatar != "" && !validWebURL(m.Avatar) {
		return fmt.Errorf("avatar must be an https or root-local URL")
	}
	if err := normalizeLinks(m); err != nil {
		return err
	}
	if err := normalizeProjects(m); err != nil {
		return err
	}
	if err := normalizeTalks(m); err != nil {
		return err
	}
	if err := normalizeAuthors(m); err != nil {
		return err
	}
	return normalizeTranslations(m)
}

func normalizeLinks(m *Member) error {
	for i := range m.Links {
		link := &m.Links[i]
		var err error
		if link.Label, err = cleanTextField("link label", link.Label); err != nil {
			return err
		}
		if link.URL, err = cleanTextField("link url", link.URL); err != nil {
			return err
		}
		if link.Label == "" {
			return fmt.Errorf("link label must not be empty")
		}
		if link.URL == "" {
			return fmt.Errorf("link url must not be empty")
		}
		if !validContactURL(link.URL) {
			return fmt.Errorf("link %q must be an https, root-local, or mailto URL", link.Label)
		}
	}
	return nil
}

func normalizeProjects(m *Member) error {
	for i := range m.Projects {
		p := &m.Projects[i]
		var err error
		if p.Name, err = cleanTextField("project name", p.Name); err != nil {
			return err
		}
		if p.URL, err = cleanTextField("project url", p.URL); err != nil {
			return err
		}
		if p.Description, err = cleanTextField("project description", p.Description); err != nil {
			return err
		}
		if p.Role, err = cleanTextField("project role", p.Role); err != nil {
			return err
		}
		if p.Name == "" {
			return fmt.Errorf("project name must not be empty")
		}
		if p.URL != "" && !validWebURL(p.URL) {
			return fmt.Errorf("project %q url must be an https or root-local URL", p.Name)
		}
	}
	return nil
}

func normalizeTalks(m *Member) error {
	for i := range m.Talks {
		talk := &m.Talks[i]
		var err error
		if talk.Title, err = cleanTextField("talk title", talk.Title); err != nil {
			return err
		}
		if talk.Event, err = cleanTextField("talk event", talk.Event); err != nil {
			return err
		}
		if talk.Date, err = cleanTextField("talk date", talk.Date); err != nil {
			return err
		}
		if talk.URL, err = cleanTextField("talk url", talk.URL); err != nil {
			return err
		}
		if talk.Title == "" {
			return fmt.Errorf("talk title must not be empty")
		}
		if talk.Date != "" {
			if _, err := time.Parse(time.DateOnly, talk.Date); err != nil {
				return fmt.Errorf("talk %q date must be YYYY-MM-DD", talk.Title)
			}
		}
		if talk.URL != "" && !validWebURL(talk.URL) {
			return fmt.Errorf("talk %q url must be an https or root-local URL", talk.Title)
		}
	}
	return nil
}

func normalizeAuthors(m *Member) error {
	authors := make([]string, 0, len(m.Authors))
	seen := make(map[string]struct{}, len(m.Authors))
	for _, a := range m.Authors {
		var err error
		if a, err = cleanTextField("author", a); err != nil {
			return err
		}
		key := normalizeClaim(a)
		if key == "" {
			return fmt.Errorf("author must not be empty")
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		authors = append(authors, a)
	}
	if m.Authors != nil {
		m.Authors = authors
	}
	return nil
}

func normalizeTranslations(m *Member) error {
	for lang, tr := range m.Translations {
		if !IsSupportedLanguage(lang) {
			return fmt.Errorf("unsupported translation language %q: member profiles are generated only for supported languages (%s)", lang, strings.Join(SupportedLanguages, ", "))
		}
		var err error
		if tr.Name, err = cleanTextField("translation name", tr.Name); err != nil {
			return err
		}
		if tr.Bio, err = cleanTextField("translation bio", tr.Bio); err != nil {
			return err
		}
		m.Translations[lang] = tr
	}
	return nil
}

func validWebURL(raw string) bool {
	return validateURL(raw, false)
}

func validContactURL(raw string) bool {
	return validateURL(raw, true)
}

func validateURL(raw string, allowMailto bool) bool {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n\\") {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(raw, "/") {
		return validRootLocalURL(raw)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "mailto":
		return allowMailto && validMailto(u)
	case "https":
		return u.Opaque == "" && u.Host != "" && u.User == nil && validHost(u.Hostname()) && validPort(u)
	default:
		return false
	}
}

func validRootLocalURL(raw string) bool {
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

func validPort(u *url.URL) bool {
	port := u.Port()
	if port == "" {
		return true
	}
	n, err := parsePortNumber(port)
	return err == nil && n >= 1 && n <= 65535
}

func parsePortNumber(s string) (int, error) {
	n := 0
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("invalid port %q", s)
		}
		n = n*10 + int(c-'0')
		if n > 65535 {
			return 0, fmt.Errorf("invalid port %q", s)
		}
	}
	if len(s) == 0 {
		return 0, fmt.Errorf("invalid port %q", s)
	}
	return n, nil
}

func validMailto(u *url.URL) bool {
	addr := u.Opaque
	if i := strings.IndexByte(addr, '?'); i >= 0 {
		addr = addr[:i]
	}
	decoded, err := url.PathUnescape(addr)
	if err != nil || decoded == "" || strings.ContainsAny(decoded, ",;") {
		return false
	}
	parsed, err := mail.ParseAddress(decoded)
	if err != nil || parsed.Address != decoded {
		return false
	}
	return strings.Contains(parsed.Address, "@")
}

func validHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := range len(label) {
			if !isAlphanum(label[i]) && label[i] != '-' {
				return false
			}
		}
	}
	return true
}

func normalizeClaim(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	return strings.ToLower(s)
}

func (m Member) claimKeys() []string {
	keys := make([]string, 0, 2+len(m.Authors))
	seen := make(map[string]struct{})
	add := func(s string) {
		k := normalizeClaim(s)
		if k == "" {
			return
		}
		if _, dup := seen[k]; dup {
			return
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	add(m.Handle)
	add("@" + m.Handle)
	add(m.Name)
	for _, a := range m.Authors {
		add(a)
	}
	for _, tr := range m.Translations {
		add(tr.Name)
	}
	return keys
}

func checkMemberClaims(members []Member) error {
	claimed := make(map[string]string)
	for _, m := range members {
		for _, k := range m.claimKeys() {
			if other, dup := claimed[k]; dup && other != m.Handle {
				return fmt.Errorf("author %q is claimed by both %q and %q", k, other, m.Handle)
			}
			claimed[k] = m.Handle
		}
	}
	return nil
}

// Localized returns a copy of the member with Name and Bio replaced by the
// translation for lang where present and non-empty, falling back to the
// base values. Languages without a translation return the base copy.
func (m Member) Localized(lang Lang) Member {
	out := m
	out.Links = slices.Clone(m.Links)
	out.Projects = slices.Clone(m.Projects)
	out.Talks = slices.Clone(m.Talks)
	out.Authors = slices.Clone(m.Authors)
	out.Translations = maps.Clone(m.Translations)
	tr, ok := m.Translations[lang]
	if !ok {
		return out
	}
	if tr.Name != "" {
		out.Name = tr.Name
	}
	if tr.Bio != "" {
		out.Bio = tr.Bio
	}
	return out
}

// Writing returns the non-hidden posts attributed to this member, sorted by
// date descending with URL as the deterministic tie-break. Attribution uses
// the post's main (canonical) author metadata and matches exactly and
// case-insensitively against the handle, "@handle", name, translated names,
// and explicit Authors aliases. For each post the article uses the variant
// for lang when the generator emits one (a known language with a
// translation present, or lang matching the main document); otherwise it
// falls back to the original document and its emitted path. Only blog
// posts are attributed: a post counts as a blog post when its source
// file is under root/blog/ (when FilePath is present) and its published
// path is under /blog/, and package pages are excluded even when the
// byline matches a claim.
func (m Member) Writing(posts map[string]*Post, lang Lang) []MemberArticle {
	claims := make(map[string]struct{})
	for _, k := range m.claimKeys() {
		claims[k] = struct{}{}
	}
	requested := cmp.Or(string(lang), LangEnglish)
	articles := make([]MemberArticle, 0)
	for _, post := range posts {
		if article, ok := m.articleForPost(post, requested, claims); ok {
			articles = append(articles, article)
		}
	}
	slices.SortFunc(articles, func(a, b MemberArticle) int {
		return cmp.Or(
			b.Date.Compare(a.Date),
			cmp.Compare(a.URL, b.URL),
			cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.Description, b.Description),
		)
	})
	return articles
}

func (m Member) articleForPost(post *Post, requested string, claims map[string]struct{}) (MemberArticle, bool) {
	if post == nil {
		return MemberArticle{}, false
	}
	if post.Main != nil && post.Main.Metadata.Hidden {
		return MemberArticle{}, false
	}
	doc, docLang := post.variantDocument(requested)
	if doc == nil || doc.Metadata.Hidden {
		return MemberArticle{}, false
	}
	author := ""
	if post.Main != nil {
		author = post.Main.Metadata.Author
	}
	if strings.TrimSpace(author) == "" {
		author = doc.Metadata.Author
	}
	if _, ok := claims[normalizeClaim(author)]; !ok {
		return MemberArticle{}, false
	}
	path := cmp.Or(strings.TrimSpace(post.Path), strings.TrimSpace(doc.Metadata.Path))
	if post.Main != nil {
		path = cmp.Or(path, strings.TrimSpace(post.Main.Metadata.Path))
	}
	if path == "" {
		return MemberArticle{}, false
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if !isBlogPost(post, path) {
		return MemberArticle{}, false
	}
	title := doc.Metadata.Title
	description := doc.Metadata.Description
	date := doc.Metadata.Date
	if post.Main != nil && doc != post.Main {
		title = cmp.Or(title, post.Main.Metadata.Title)
		description = cmp.Or(description, post.Main.Metadata.Description)
		if date.IsZero() {
			date = post.Main.Metadata.Date
		}
	}
	return MemberArticle{
		Title:       title,
		URL:         localizedPath(docLang, path),
		Description: description,
		Date:        date,
	}, true
}

func (p *Post) variantDocument(lang string) (*Document, string) {
	if p.Main != nil {
		mainLang := p.Main.Metadata.Language
		if lang == mainLang {
			return p.Main, mainLang
		}
		if doc, ok := p.Translated[lang]; ok && doc != nil && (IsSupportedLanguage(lang) || IsLegacyLanguage(lang)) {
			return doc, lang
		}
		return p.Main, mainLang
	}
	if doc, ok := p.Translated[lang]; ok && doc != nil && (IsSupportedLanguage(lang) || IsLegacyLanguage(lang)) {
		return doc, lang
	}
	return nil, ""
}

// isBlogPost reports whether a post is a blog post. Its published path
// must be under /blog/ (the trailing slash enforces a segment boundary,
// so /blog and /blogx/... fail). When FilePath is present, the source
// directory decides: the source file must be under root/blog/, and
// GoPackage does not veto, because genuine root/blog articles carry
// go_package metadata and a root/packages page can carry a /blog/posts/
// path. When FilePath is absent, it falls back to the feeds.go
// isPackagePost rule (in the main package, so it cannot be imported from
// types), under which package pages are not blog posts.
func isBlogPost(post *Post, path string) bool {
	if post == nil || !strings.HasPrefix(path, "/blog/") {
		return false
	}
	filePath := strings.ReplaceAll(strings.TrimSpace(post.FilePath), "\\", "/")
	if filePath == "" {
		return post.Main == nil || post.Main.Metadata.GoPackage == ""
	}
	prev := ""
	prevWasRootBlog := false
	for seg := range strings.SplitSeq(filePath, "/") {
		if seg == "" || seg == "." {
			continue
		}
		if prevWasRootBlog {
			return true
		}
		prevWasRootBlog = prev == "root" && seg == "blog"
		prev = seg
	}
	return false
}

func localizedPath(docLang, path string) string {
	if docLang == "" || docLang == LangEnglish {
		return path
	}
	return "/" + docLang + path
}
