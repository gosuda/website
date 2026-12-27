package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gosuda.org/website/internal/types"
	"gosuda.org/website/view/layout"
)

type parsedGoImport struct {
	Prefix   string
	VCS      string
	RepoRoot string
}

// parseGoImportMeta mirrors cmd/go/internal/vcs/discovery.go (parseMetaGoImports).
func parseGoImportMeta(t *testing.T, htmlBody string) []parsedGoImport {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(htmlBody))
	d.Strict = false
	var imports []parsedGoImport
	for {
		tok, err := d.RawToken()
		if err != nil {
			if err != io.EOF && len(imports) == 0 {
				t.Fatalf("xml decode failed before finding go-import: %v", err)
			}
			break
		}
		if e, ok := tok.(xml.StartElement); ok && strings.EqualFold(e.Name.Local, "body") {
			break
		}
		if e, ok := tok.(xml.EndElement); ok && strings.EqualFold(e.Name.Local, "head") {
			break
		}
		e, ok := tok.(xml.StartElement)
		if !ok || !strings.EqualFold(e.Name.Local, "meta") {
			continue
		}
		var name, content string
		for _, a := range e.Attr {
			if strings.EqualFold(a.Name.Local, "name") {
				name = a.Value
			} else if strings.EqualFold(a.Name.Local, "content") {
				content = a.Value
			}
		}
		if name != "go-import" {
			continue
		}
		fields := strings.Fields(content)
		if len(fields) >= 3 {
			imports = append(imports, parsedGoImport{
				Prefix:   fields[0],
				VCS:      fields[1],
				RepoRoot: fields[2],
			})
		}
	}
	return imports
}

func TestHeadRendersGoImportBeforeScript(t *testing.T) {
	meta := &layout.Metadata{
		Language: "en",
		Title:    "pqc",
		BaseURL:  "https://gosuda.org",
		URL:      "https://gosuda.org/pqc",
		GoImport: "gosuda.org/pqc git https://github.com/gosuda/pqc.git",
	}

	var buf bytes.Buffer
	if err := layout.Head(meta).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render Head: %v", err)
	}
	rendered := buf.String()

	goImportIdx := strings.Index(rendered, `name="go-import"`)
	scriptIdx := strings.Index(rendered, "<script")
	if goImportIdx < 0 {
		t.Fatalf("go-import meta tag not found in rendered head: %s", rendered)
	}
	if scriptIdx < 0 {
		t.Fatalf("script tag not found in rendered head: %s", rendered)
	}
	if goImportIdx >= scriptIdx {
		t.Fatalf("expected go-import meta tag (index %d) before <script> (index %d)", goImportIdx, scriptIdx)
	}

	imports := parseGoImportMeta(t, rendered)
	if len(imports) != 1 {
		t.Fatalf("expected 1 go-import meta tag, got %d: %+v", len(imports), imports)
	}
	want := parsedGoImport{
		Prefix:   "gosuda.org/pqc",
		VCS:      "git",
		RepoRoot: "https://github.com/gosuda/pqc.git",
	}
	if imports[0] != want {
		t.Fatalf("got %+v, want %+v", imports[0], want)
	}
}

func TestCollectGoVanityPackagesAndRoutes(t *testing.T) {
	posts := map[string]*types.Post{
		"pqc": {
			ID:   "pqc",
			Path: "/pqc",
			Main: &types.Document{
				Metadata: types.Metadata{
					Language:  types.LangEnglish,
					Path:      "/pqc",
					GoPackage: "gosuda.org/pqc",
					GoRepoURL: "https://github.com/gosuda/pqc.git",
				},
			},
		},
		"randflake": {
			ID:   "randflake",
			Path: "/randflake",
			Main: &types.Document{
				Metadata: types.Metadata{
					Language:  types.LangEnglish,
					Path:      "/randflake",
					GoPackage: "gosuda.org/randflake",
					GoRepoURL: "https://github.com/gosuda/randflake.git",
				},
			},
		},
		"randflake-v2": {
			ID:   "randflake-v2",
			Path: "/randflake/v2",
			Main: &types.Document{
				Metadata: types.Metadata{
					Language:  types.LangEnglish,
					Path:      "/randflake/v2",
					GoPackage: "gosuda.org/randflake/v2",
					GoRepoURL: "https://github.com/gosuda/randflake.git",
				},
			},
		},
		"portal-dup": {
			ID:   "portal-dup",
			Path: "/blog/posts/portal-tunnel",
			Main: &types.Document{
				Metadata: types.Metadata{
					Language:  types.LangEnglish,
					Path:      "/blog/posts/portal-tunnel",
					GoPackage: "gosuda.org/portal",
					GoRepoURL: "https://github.com/gosuda/portal.git",
				},
			},
		},
		"portal": {
			ID:   "portal",
			Path: "/portal",
			Main: &types.Document{
				Metadata: types.Metadata{
					Language:  types.LangEnglish,
					Path:      "/portal",
					GoPackage: "gosuda.org/portal",
					GoRepoURL: "https://github.com/gosuda/portal.git",
				},
			},
		},
		"external-pkg": {
			ID:   "external-pkg",
			Path: "/blog/posts/gvx",
			Main: &types.Document{
				Metadata: types.Metadata{
					Language:  types.LangEnglish,
					Path:      "/blog/posts/gvx",
					GoPackage: "z.gfire.dev/gvx",
					GoRepoURL: "https://github.com/gfire-sigs/gvx.git",
				},
			},
		},
	}

	pkgs, err := collectGoVanityPackages(posts, "gosuda.org")
	if err != nil {
		t.Fatalf("collectGoVanityPackages: %v", err)
	}

	if len(pkgs) != 4 {
		t.Fatalf("expected 4 gosuda.org packages, got %d: %+v", len(pkgs), pkgs)
	}
	// Longest prefix must come first.
	if pkgs[0].Prefix != "gosuda.org/randflake/v2" {
		t.Fatalf("expected longest prefix gosuda.org/randflake/v2 first, got %q", pkgs[0].Prefix)
	}

	routes, err := buildPagesRoutes(pkgs, posts)
	if err != nil {
		t.Fatalf("buildPagesRoutes: %v", err)
	}

	wantInclude := []string{"/portal/*", "/pqc/*", "/randflake/*", "/z/*"}
	if !slices.Equal(routes.Include, wantInclude) {
		t.Fatalf("include = %v, want %v", routes.Include, wantInclude)
	}

	wantExclude := []string{"/randflake/v2", "/randflake/v2.md"}
	if !slices.Equal(routes.Exclude, wantExclude) {
		t.Fatalf("exclude = %v, want %v", routes.Exclude, wantExclude)
	}
}

func TestCollectGoVanityPackagesRejectsConflict(t *testing.T) {
	posts := map[string]*types.Post{
		"a": {
			ID:   "a",
			Path: "/foo",
			Main: &types.Document{
				Metadata: types.Metadata{
					GoPackage: "gosuda.org/foo",
					GoRepoURL: "https://github.com/gosuda/foo.git",
				},
			},
		},
		"b": {
			ID:   "b",
			Path: "/blog/foo",
			Main: &types.Document{
				Metadata: types.Metadata{
					GoPackage: "gosuda.org/foo",
					GoRepoURL: "https://github.com/gosuda/other.git",
				},
			},
		},
	}

	if _, err := collectGoVanityPackages(posts, "gosuda.org"); err == nil {
		t.Fatal("expected error for conflicting go_repourl, got nil")
	}
}

func TestValidatePagesRoutesEnforcesCloudflareLimit(t *testing.T) {
	inc := make([]string, 0, pagesRoutesMaxRules+1)
	for i := 0; i < pagesRoutesMaxRules+1; i++ {
		inc = append(inc, "/pkg"+string(rune('a'+i%26))+string(rune('0'+i/26))+"/*")
	}
	err := validatePagesRoutes(pagesRoutesConfig{
		Version: pagesRoutesVersion,
		Include: inc,
	})
	if err == nil {
		t.Fatal("expected error when rule count exceeds 100, got nil")
	}
}

func TestRootPackagesVanityRoutesValid(t *testing.T) {
	list, err := generateFileList(rootDir)
	if err != nil {
		t.Fatalf("generateFileList: %v", err)
	}

	posts := make(map[string]*types.Post)
	for _, path := range list {
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".md" && ext != ".markdown" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		doc, err := parseMarkdown(path, data)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		id := doc.Metadata.ID
		if id == "" {
			id = path
		}
		posts[id] = &types.Post{
			ID:   id,
			Path: doc.Metadata.Path,
			Main: doc,
		}
	}

	host, err := vanityHostFromBaseURL(baseURL)
	if err != nil {
		t.Fatalf("vanityHostFromBaseURL: %v", err)
	}
	pkgs, err := collectGoVanityPackages(posts, host)
	if err != nil {
		t.Fatalf("collectGoVanityPackages: %v", err)
	}
	routes, err := buildPagesRoutes(pkgs, posts)
	if err != nil {
		t.Fatalf("buildPagesRoutes: %v", err)
	}

	if !slices.Contains(routes.Include, "/pqc/*") {
		t.Fatalf("expected /pqc/* in include rules, got %v", routes.Include)
	}
	if !slices.Contains(routes.Include, "/z/*") {
		t.Fatalf("expected /z/* in include rules, got %v", routes.Include)
	}
	if !slices.Contains(routes.Exclude, "/randflake/v2") {
		t.Fatalf("expected /randflake/v2 in exclude rules, got %v", routes.Exclude)
	}
	if total := len(routes.Include) + len(routes.Exclude); total > pagesRoutesMaxRules {
		t.Fatalf("total _routes.json rules %d exceeds %d", total, pagesRoutesMaxRules)
	}
}

func findJSRuntime() (string, []string) {
	if p, err := exec.LookPath("bun"); err == nil {
		return p, []string{"run"}
	}
	if p, err := exec.LookPath("node"); err == nil {
		return p, nil
	}
	return "", nil
}

func TestGeneratedWorkerBehavior(t *testing.T) {
	bin, prefixArgs := findJSRuntime()
	if bin == "" {
		t.Skip("neither bun nor node found in PATH")
	}

	pkgs := []goVanityPackage{
		{Prefix: "gosuda.org/z/override", Path: "/z/override", Repo: "https://github.com/gosuda/custom-override.git"},
		{Prefix: "gosuda.org/randflake/v2", Path: "/randflake/v2", Repo: "https://github.com/gosuda/randflake.git"},
		{Prefix: "gosuda.org/randflake", Path: "/randflake", Repo: "https://github.com/gosuda/randflake.git"},
		{Prefix: "gosuda.org/pqc", Path: "/pqc", Repo: "https://github.com/gosuda/pqc.git"},
	}

	workerSrc, err := renderPagesWorkerJS("gosuda.org", pkgs)
	if err != nil {
		t.Fatalf("renderPagesWorkerJS: %v", err)
	}

	tmpDir := t.TempDir()
	workerPath := filepath.Join(tmpDir, "_worker.mjs")
	if err := os.WriteFile(workerPath, []byte(workerSrc), 0644); err != nil {
		t.Fatalf("write worker: %v", err)
	}

	type testCase struct {
		Name             string `json:"name"`
		Method           string `json:"method"`
		URL              string `json:"url"`
		WantStatus       int    `json:"wantStatus"`
		WantLocation     string `json:"wantLocation"`
		WantGoImport     string `json:"wantGoImport"`
		WantGoSource     string `json:"wantGoSource"`
		WantEmptyBody    bool   `json:"wantEmptyBody"`
		WantAssetPassth  bool   `json:"wantAssetPassth"`
		StaticAssetPaths bool   `json:"-"`
	}

	cases := []testCase{
		{
			Name:         "pqc submodule conservative",
			Method:       "GET",
			URL:          "https://gosuda.org/pqc/conservative?go-get=1",
			WantStatus:   200,
			WantGoImport: "gosuda.org/pqc git https://github.com/gosuda/pqc.git",
			WantGoSource: "gosuda.org/pqc https://github.com/gosuda/pqc https://github.com/gosuda/pqc/tree/HEAD{/dir} https://github.com/gosuda/pqc/blob/HEAD{/dir}/{file}#L{line}",
		},
		{
			Name:         "pqc submodule exp nested",
			Method:       "GET",
			URL:          "https://gosuda.org/pqc/exp/kem?go-get=1",
			WantStatus:   200,
			WantGoImport: "gosuda.org/pqc git https://github.com/gosuda/pqc.git",
		},
		{
			Name:          "pqc submodule HEAD",
			Method:        "HEAD",
			URL:           "https://gosuda.org/pqc/conservative?go-get=1",
			WantStatus:    200,
			WantEmptyBody: true,
		},
		{
			Name:         "pqc trailing slash with go-get",
			Method:       "GET",
			URL:          "https://gosuda.org/pqc/?go-get=1",
			WantStatus:   200,
			WantGoImport: "gosuda.org/pqc git https://github.com/gosuda/pqc.git",
		},
		{
			Name:            "pqc subpath browser without go-get falls through to 404 asset",
			Method:          "GET",
			URL:             "https://gosuda.org/pqc/conservative",
			WantStatus:      404,
			WantAssetPassth: true,
		},
		{
			Name:         "randflake v2 subpath longest prefix match",
			Method:       "GET",
			URL:          "https://gosuda.org/randflake/v2/legacy?go-get=1",
			WantStatus:   200,
			WantGoImport: "gosuda.org/randflake/v2 git https://github.com/gosuda/randflake.git",
		},
		{
			Name:         "randflake v1 subpath match",
			Method:       "GET",
			URL:          "https://gosuda.org/randflake/subpkg?go-get=1",
			WantStatus:   200,
			WantGoImport: "gosuda.org/randflake git https://github.com/gosuda/randflake.git",
		},
		{
			Name:         "wildcard z root repo",
			Method:       "GET",
			URL:          "https://gosuda.org/z/myrepo?go-get=1",
			WantStatus:   200,
			WantGoImport: "gosuda.org/z/myrepo git https://github.com/gosuda/myrepo",
			WantGoSource: "gosuda.org/z/myrepo https://github.com/gosuda/myrepo https://github.com/gosuda/myrepo/tree/HEAD{/dir} https://github.com/gosuda/myrepo/blob/HEAD{/dir}/{file}#L{line}",
		},
		{
			Name:         "wildcard z nested submodule",
			Method:       "GET",
			URL:          "https://gosuda.org/z/my.repo_1-test/v2/sub/pkg?go-get=1",
			WantStatus:   200,
			WantGoImport: "gosuda.org/z/my.repo_1-test git https://github.com/gosuda/my.repo_1-test",
		},
		{
			Name:          "wildcard z browser redirect root",
			Method:        "GET",
			URL:           "https://gosuda.org/z/myrepo",
			WantStatus:    302,
			WantLocation:  "https://github.com/gosuda/myrepo",
			WantEmptyBody: true,
		},
		{
			Name:          "wildcard z browser redirect subpath",
			Method:        "GET",
			URL:           "https://gosuda.org/z/myrepo/sub/pkg",
			WantStatus:    302,
			WantLocation:  "https://github.com/gosuda/myrepo",
			WantEmptyBody: true,
		},
		{
			Name:            "wildcard z static asset takes precedence for browser",
			Method:          "GET",
			URL:             "https://gosuda.org/z/static-page",
			WantStatus:      200,
			WantAssetPassth: true,
		},
		{
			Name:         "explicit package under z overrides wildcard",
			Method:       "GET",
			URL:          "https://gosuda.org/z/override/sub?go-get=1",
			WantStatus:   200,
			WantGoImport: "gosuda.org/z/override git https://github.com/gosuda/custom-override.git",
		},
		{
			Name:            "wildcard z bare trailing slash returns 404",
			Method:          "GET",
			URL:             "https://gosuda.org/z/?go-get=1",
			WantStatus:      404,
			WantAssetPassth: true,
		},
		{
			Name:            "wildcard z rejects dotdot traversal",
			Method:          "GET",
			URL:             "https://gosuda.org/z/..%2Fevil?go-get=1",
			WantStatus:      404,
			WantAssetPassth: true,
		},
		{
			Name:            "wildcard z rejects encoded slash in repo name",
			Method:          "GET",
			URL:             "https://gosuda.org/z/foo%2Fbar?go-get=1",
			WantStatus:      404,
			WantAssetPassth: true,
		},
		{
			Name:            "wildcard z rejects leading dot repo name",
			Method:          "GET",
			URL:             "https://gosuda.org/z/.hidden?go-get=1",
			WantStatus:      404,
			WantAssetPassth: true,
		},
		{
			Name:            "wildcard z rejects .git suffix",
			Method:          "GET",
			URL:             "https://gosuda.org/z/myrepo.git?go-get=1",
			WantStatus:      404,
			WantAssetPassth: true,
		},
		{
			Name:            "wildcard z rejects double slash",
			Method:          "GET",
			URL:             "https://gosuda.org/z//myrepo?go-get=1",
			WantStatus:      404,
			WantAssetPassth: true,
		},
		{
			Name:            "wildcard z rejects invalid percent encoding",
			Method:          "GET",
			URL:             "https://gosuda.org/z/%ZZ?go-get=1",
			WantStatus:      404,
			WantAssetPassth: true,
		},
		{
			Name:            "POST falls through to assets",
			Method:          "POST",
			URL:             "https://gosuda.org/z/myrepo?go-get=1",
			WantStatus:      404,
			WantAssetPassth: true,
		},
	}

	casesJSON, err := json.Marshal(cases)
	if err != nil {
		t.Fatalf("marshal cases: %v", err)
	}

	harness := `
import worker from "./_worker.mjs";

const cases = ` + string(casesJSON) + `;
const env = {
  ASSETS: {
    async fetch(req) {
      const u = new URL(req.url);
      if (u.pathname === "/z/static-page") {
        return new Response("static-ok", { status: 200, headers: { "X-From-Assets": "1" } });
      }
      return new Response("not-found", { status: 404, headers: { "X-From-Assets": "1" } });
    },
  },
};

const results = [];
for (const tc of cases) {
  const req = new Request(tc.url, { method: tc.method });
  const resp = await worker.fetch(req, env);
  const body = await resp.text();
  results.push({
    name: tc.name,
    status: resp.status,
    location: resp.headers.get("location") || "",
    fromAssets: resp.headers.get("x-from-assets") === "1",
    body,
  });
}
console.log(JSON.stringify(results));
`
	harnessPath := filepath.Join(tmpDir, "harness.mjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0644); err != nil {
		t.Fatalf("write harness: %v", err)
	}

	args := append(prefixArgs, harnessPath)
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run worker harness (%s): %v\noutput:\n%s", bin, err, string(out))
	}

	var results []struct {
		Name       string `json:"name"`
		Status     int    `json:"status"`
		Location   string `json:"location"`
		FromAssets bool   `json:"fromAssets"`
		Body       string `json:"body"`
	}
	if err := json.Unmarshal(out, &results); err != nil {
		t.Fatalf("unmarshal harness output: %v\nraw:\n%s", err, string(out))
	}
	if len(results) != len(cases) {
		t.Fatalf("got %d results, want %d", len(results), len(cases))
	}

	for i, tc := range cases {
		res := results[i]
		t.Run(tc.Name, func(t *testing.T) {
			if res.Status != tc.WantStatus {
				t.Fatalf("status = %d, want %d (body=%q)", res.Status, tc.WantStatus, res.Body)
			}
			if res.Location != tc.WantLocation {
				t.Fatalf("location = %q, want %q", res.Location, tc.WantLocation)
			}
			if res.FromAssets != tc.WantAssetPassth {
				t.Fatalf("fromAssets = %v, want %v", res.FromAssets, tc.WantAssetPassth)
			}
			if tc.WantEmptyBody && res.Body != "" {
				t.Fatalf("expected empty body, got %q", res.Body)
			}
			if tc.WantGoImport != "" {
				imports := parseGoImportMeta(t, res.Body)
				if len(imports) != 1 {
					t.Fatalf("expected 1 go-import tag, got %d: %+v\nbody:\n%s", len(imports), imports, res.Body)
				}
				got := imports[0].Prefix + " " + imports[0].VCS + " " + imports[0].RepoRoot
				if got != tc.WantGoImport {
					t.Fatalf("go-import = %q, want %q", got, tc.WantGoImport)
				}
			}
			if tc.WantGoSource != "" {
				wantTag := `<meta name="go-source" content="` + tc.WantGoSource + `">`
				if !strings.Contains(res.Body, wantTag) {
					t.Fatalf("expected go-source tag %q in body:\n%s", wantTag, res.Body)
				}
			}
		})
	}
}
