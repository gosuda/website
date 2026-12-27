package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rs/zerolog/log"
	"gosuda.org/website/internal/types"
)

const (
	pagesRoutesVersion  = 1
	pagesRoutesMaxRules = 100
	pagesRoutesMaxLen   = 100

	vanityWildcardPrefix = "/z"
	vanityWildcardOrgURL = "https://github.com/gosuda"
)

type goVanityPackage struct {
	Prefix string `json:"prefix"`
	Path   string `json:"-"`
	Repo   string `json:"repo"`
}

type pagesRoutesConfig struct {
	Version int      `json:"version"`
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

func vanityHostFromBaseURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse baseURL %q: %w", raw, err)
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", fmt.Errorf("empty host in baseURL %q", raw)
	}
	return host, nil
}

func collectGoVanityPackages(posts map[string]*types.Post, host string) ([]goVanityPackage, error) {
	seen := make(map[string]goVanityPackage)
	prefixWithSlash := host + "/"

	for _, post := range posts {
		if post == nil || post.Main == nil {
			continue
		}
		pkg := strings.TrimRight(strings.TrimSpace(post.Main.Metadata.GoPackage), "/")
		repo := strings.TrimSpace(post.Main.Metadata.GoRepoURL)
		if pkg == "" || !strings.HasPrefix(pkg, prefixWithSlash) {
			continue
		}
		if repo == "" {
			return nil, fmt.Errorf("go_package %q has empty go_repourl", pkg)
		}
		if existing, ok := seen[pkg]; ok {
			if existing.Repo != repo {
				return nil, fmt.Errorf("conflicting go_repourl for %q: %q vs %q", pkg, existing.Repo, repo)
			}
			continue
		}
		relPath := strings.TrimPrefix(pkg, host)
		seen[pkg] = goVanityPackage{
			Prefix: pkg,
			Path:   relPath,
			Repo:   repo,
		}
	}

	pkgs := make([]goVanityPackage, 0, len(seen))
	for _, p := range seen {
		pkgs = append(pkgs, p)
	}

	// Longest prefix first so the worker performs longest-prefix matching with a linear scan.
	sort.Slice(pkgs, func(i, j int) bool {
		if len(pkgs[i].Prefix) != len(pkgs[j].Prefix) {
			return len(pkgs[i].Prefix) > len(pkgs[j].Prefix)
		}
		return pkgs[i].Prefix < pkgs[j].Prefix
	})

	return pkgs, nil
}

func buildPagesRoutes(pkgs []goVanityPackage, posts map[string]*types.Post) (pagesRoutesConfig, error) {
	candidateSet := map[string]struct{}{
		vanityWildcardPrefix: {},
	}
	for _, pkg := range pkgs {
		if pkg.Path != "" {
			candidateSet[pkg.Path] = struct{}{}
		}
	}

	candidates := make([]string, 0, len(candidateSet))
	for p := range candidateSet {
		candidates = append(candidates, p)
	}
	// Shortest first so parent prefixes are accepted before nested ones.
	sort.Slice(candidates, func(i, j int) bool {
		if len(candidates[i]) != len(candidates[j]) {
			return len(candidates[i]) < len(candidates[j])
		}
		return candidates[i] < candidates[j]
	})

	var parents []string
	for _, p := range candidates {
		covered := false
		for _, parent := range parents {
			if p == parent || strings.HasPrefix(p, parent+"/") {
				covered = true
				break
			}
		}
		if !covered {
			parents = append(parents, p)
		}
	}

	include := make([]string, 0, len(parents))
	for _, parent := range parents {
		include = append(include, parent+"/*")
	}
	sort.Strings(include)

	excludeSet := make(map[string]struct{})
	for _, post := range posts {
		if post == nil || post.Main == nil || post.Path == "" {
			continue
		}
		hasEnglish := post.Main.Metadata.Language == types.LangEnglish
		if !hasEnglish && post.Translated != nil {
			_, hasEnglish = post.Translated[types.LangEnglish]
		}
		if !hasEnglish {
			continue
		}

		matchedParent := false
		for _, parent := range parents {
			if strings.HasPrefix(post.Path, parent+"/") {
				matchedParent = true
				break
			}
		}
		if !matchedParent {
			continue
		}

		excludeSet[post.Path] = struct{}{}
		if strings.HasSuffix(post.Path, "/") {
			excludeSet[post.Path+"index.md"] = struct{}{}
		} else {
			excludeSet[post.Path+".md"] = struct{}{}
		}
	}

	exclude := make([]string, 0, len(excludeSet))
	for p := range excludeSet {
		exclude = append(exclude, p)
	}
	sort.Strings(exclude)

	cfg := pagesRoutesConfig{
		Version: pagesRoutesVersion,
		Include: include,
		Exclude: exclude,
	}

	if err := validatePagesRoutes(cfg); err != nil {
		return pagesRoutesConfig{}, err
	}
	return cfg, nil
}

func validatePagesRoutes(cfg pagesRoutesConfig) error {
	if len(cfg.Include) == 0 {
		return fmt.Errorf("_routes.json must contain at least one include rule")
	}
	total := len(cfg.Include) + len(cfg.Exclude)
	if total > pagesRoutesMaxRules {
		return fmt.Errorf("_routes.json has %d rules (include=%d, exclude=%d), exceeding Cloudflare Pages limit of %d", total, len(cfg.Include), len(cfg.Exclude), pagesRoutesMaxRules)
	}
	for _, rule := range cfg.Include {
		if len(rule) > pagesRoutesMaxLen {
			return fmt.Errorf("_routes.json include rule %q exceeds %d characters", rule, pagesRoutesMaxLen)
		}
	}
	for _, rule := range cfg.Exclude {
		if len(rule) > pagesRoutesMaxLen {
			return fmt.Errorf("_routes.json exclude rule %q exceeds %d characters", rule, pagesRoutesMaxLen)
		}
	}
	return nil
}

func renderPagesWorkerJS(host string, pkgs []goVanityPackage) (string, error) {
	hostJSON, err := json.Marshal(host)
	if err != nil {
		return "", err
	}
	orgJSON, err := json.Marshal(vanityWildcardOrgURL)
	if err != nil {
		return "", err
	}
	wildcardSeg := strings.TrimPrefix(vanityWildcardPrefix, "/")
	wildcardSegJSON, err := json.Marshal(wildcardSeg)
	if err != nil {
		return "", err
	}
	pkgsJSON, err := json.MarshalIndent(pkgs, "", "  ")
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("// Generated by website generator. Do not edit manually.\n")
	fmt.Fprintf(&b, "const VANITY_HOST = %s;\n", hostJSON)
	fmt.Fprintf(&b, "const WILDCARD_SEGMENT = %s;\n", wildcardSegJSON)
	fmt.Fprintf(&b, "const WILDCARD_ORG_URL = %s;\n", orgJSON)
	b.WriteString("const CACHE_CONTROL = \"public, max-age=300\";\n\n")
	b.WriteString("// Sorted longest-prefix first by the site generator.\n")
	fmt.Fprintf(&b, "const PACKAGES = %s;\n\n", pkgsJSON)
	b.WriteString(`const REPO_NAME_RE = /^[A-Za-z0-9_-][A-Za-z0-9._-]{0,99}$/;
const SUBPATH_SEG_RE = /^[A-Za-z0-9._~+-]+$/;

function escapeHtml(text) {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function isValidRepoName(name) {
  if (!REPO_NAME_RE.test(name)) {
    return false;
  }
  if (name === "." || name === ".." || name.startsWith(".") || name.endsWith(".")) {
    return false;
  }
  if (name.toLowerCase().endsWith(".git")) {
    return false;
  }
  return true;
}

function isValidSubpathSegment(seg) {
  if (!seg || seg === "." || seg === ".." || seg.endsWith(".")) {
    return false;
  }
  return SUBPATH_SEG_RE.test(seg);
}

function githubHomeURL(repo) {
  let u;
  try {
    u = new URL(repo);
  } catch {
    return null;
  }
  if (u.hostname.toLowerCase() !== "github.com") {
    return null;
  }
  const cleanPath = u.pathname.replace(/^\/+/, "").replace(/\/+$/, "").replace(/\.git$/, "");
  const parts = cleanPath.split("/");
  if (parts.length !== 2 || !parts[0] || !parts[1]) {
    return null;
  }
  return ` + "`https://github.com/${parts[0]}/${parts[1]}`" + `;
}

function resolveVanity(pathname) {
  if (!pathname.startsWith("/") || pathname.includes("//")) {
    return null;
  }
  const trimmedRaw = pathname.replace(/^\/+/, "").replace(/\/+$/, "");
  if (!trimmedRaw) {
    return null;
  }
  const rawSegments = trimmedRaw.split("/");
  const segments = [];
  for (const raw of rawSegments) {
    let seg;
    try {
      seg = decodeURIComponent(raw);
    } catch {
      return null;
    }
    if (seg.includes("/") || seg.includes("\\") || !isValidSubpathSegment(seg)) {
      return null;
    }
    segments.push(seg);
  }

  const importPath = ` + "`${VANITY_HOST}/${segments.join(\"/\")}`" + `;

  for (const pkg of PACKAGES) {
    if (importPath === pkg.prefix || importPath.startsWith(` + "`${pkg.prefix}/`" + `)) {
      return {
        prefix: pkg.prefix,
        repo: pkg.repo,
        redirectURL: null,
      };
    }
  }

  if (segments[0] === WILDCARD_SEGMENT && segments.length >= 2) {
    const name = segments[1];
    if (!isValidRepoName(name)) {
      return null;
    }
    const repo = ` + "`${WILDCARD_ORG_URL}/${name}`" + `;
    return {
      prefix: ` + "`${VANITY_HOST}/${WILDCARD_SEGMENT}/${name}`" + `,
      repo,
      redirectURL: repo,
    };
  }

  return null;
}

function renderVanityHTML(entry) {
  const prefix = escapeHtml(entry.prefix);
  const repo = escapeHtml(entry.repo);
  const home = githubHomeURL(entry.repo);
  let sourceTag = "";
  if (home) {
    const safeHome = escapeHtml(home);
    sourceTag = ` + "`\\n<meta name=\"go-source\" content=\"${prefix} ${safeHome} ${safeHome}/tree/HEAD{/dir} ${safeHome}/blob/HEAD{/dir}/{file}#L{line}\">`" + `;
  }
  const linkHref = home ? escapeHtml(home) : repo;
  return ` + "`<!DOCTYPE html>\\n<html>\\n<head>\\n<meta charset=\"utf-8\">\\n<meta name=\"go-import\" content=\"${prefix} git ${repo}\">${sourceTag}\\n</head>\\n<body>\\n<a href=\"${linkHref}\">${prefix}</a>\\n</body>\\n</html>\\n`" + `;
}

export default {
  async fetch(request, env) {
    if (request.method !== "GET" && request.method !== "HEAD") {
      return env.ASSETS.fetch(request);
    }

    const url = new URL(request.url);
    const goGet = url.searchParams.get("go-get") === "1";
    const entry = resolveVanity(url.pathname);

    if (goGet && entry) {
      const body = request.method === "HEAD" ? null : renderVanityHTML(entry);
      return new Response(body, {
        status: 200,
        headers: {
          "Content-Type": "text/html; charset=utf-8",
          "Cache-Control": CACHE_CONTROL,
          "X-Content-Type-Options": "nosniff",
          "Referrer-Policy": "strict-origin-when-cross-origin",
        },
      });
    }

    const assetResp = await env.ASSETS.fetch(request);
    if (assetResp.status !== 404 || !entry || !entry.redirectURL) {
      return assetResp;
    }

    return new Response(null, {
      status: 302,
      headers: {
        Location: entry.redirectURL,
        "Cache-Control": CACHE_CONTROL,
        "X-Content-Type-Options": "nosniff",
        "Referrer-Policy": "strict-origin-when-cross-origin",
      },
    });
  },
};
`)

	return b.String(), nil
}

func generateGoVanityFiles(gc *GenerationContext) error {
	log.Debug().Msg("start generating Go vanity _routes.json and _worker.js")

	host, err := vanityHostFromBaseURL(baseURL)
	if err != nil {
		return err
	}

	pkgs, err := collectGoVanityPackages(gc.DataStore.Posts, host)
	if err != nil {
		return err
	}

	routes, err := buildPagesRoutes(pkgs, gc.DataStore.Posts)
	if err != nil {
		return err
	}

	routesBytes, err := json.MarshalIndent(routes, "", "  ")
	if err != nil {
		return err
	}
	routesBytes = append(routesBytes, '\n')

	if err := os.WriteFile(filepath.Join(distDir, "_routes.json"), routesBytes, 0644); err != nil {
		return err
	}

	workerJS, err := renderPagesWorkerJS(host, pkgs)
	if err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(distDir, "_worker.js"), []byte(workerJS), 0644); err != nil {
		return err
	}

	log.Info().
		Int("packages", len(pkgs)).
		Int("include_rules", len(routes.Include)).
		Int("exclude_rules", len(routes.Exclude)).
		Msg("generated Go vanity _routes.json and _worker.js")
	return nil
}
