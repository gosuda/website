package main

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
	"gosuda.org/website/internal/ogimage"
	"gosuda.org/website/internal/types"
	"gosuda.org/website/view"
	"gosuda.org/website/view/home"
	"gosuda.org/website/view/layout"
)

func generate(gc *GenerationContext) error {
	log.Debug().Msg("start generating website")

	distInfo, err := os.Stat(distDir)
	if err == nil && distInfo.IsDir() {
		log.Debug().Msg("deleting dist directory")
		err := os.RemoveAll(distDir)
		if err != nil {
			return err
		}
		log.Debug().Msg("deleted dist directory")
	}

	log.Debug().Msg("copying static files")
	err = copyDir(publicDir, distDir)
	if err != nil {
		return err
	}
	log.Debug().Msg("copied static files")

	log.Debug().Msg("creating root file index")
	list, err := generateFileList(rootDir)
	if err != nil {
		return err
	}

	if err := processRootMarkdownFiles(gc, list); err != nil {
		return err
	}

	runTranslationJobs(gc)

	// One-way sync: raw translation files in translations/ override DB entries.
	if updated, err := syncTranslationsFromDir(gc.DataStore, translationsDir); err != nil {
		return err
	} else if updated > 0 {
		log.Info().Int("updated", updated).Msg("synced raw translation files into datastore")
	}

	// Remove unused posts
	for id := range gc.DataStore.Posts {
		if _, ok := gc.UsedPosts[id]; !ok {
			log.Debug().Str("id", id).Msgf("removing unused post %s", id)
			delete(gc.DataStore.Posts, id)
		}
	}

	gh, err := fetchGitHubStats("gosuda")
	if err != nil {
		log.Warn().Err(err).Msg("failed to fetch github stats, hiding them on the home page")
	}

	for _, lang := range types.SupportedLanguages {
		err = generateIndex(gc, lang, gh)
		if err != nil {
			return err
		}
	}

	// Render post pages for active languages and any unchanged posts that still hold legacy translations.
	for _, lang := range types.AllLanguages() {
		err = generatePostPages(gc, lang)
		if err != nil {
			return err
		}
		err = generateMemberPages(gc, lang)
		if err != nil {
			return err
		}
	}

	err = generateGlobalFeed(gc)
	if err != nil {
		return err
	}

	for _, lang := range types.SupportedLanguages {
		if lang == "en" {
			continue
		}
		err = generateLocalFeed(gc, lang)
		if err != nil {
			return err
		}
	}

	err = generateLLMsTxt(gc)
	if err != nil {
		return err
	}

	err = minifyDir(distDir)
	if err != nil {
		return err
	}

	err = generateGoVanityFiles(gc)
	if err != nil {
		return err
	}

	log.Debug().Msg("done generating website")
	return nil
}

// processRootMarkdownFiles processes every markdown file in list, failing fast
// on the first error. A malformed post stops the build instead of being skipped
// and then pruned from the database below, which would silently drop its saved
// translations from the published database.
func processRootMarkdownFiles(gc *GenerationContext, list []string) error {
	for _, path := range list {
		log.Debug().Str("path", path).Msgf("processing file %s", path)
		switch strings.ToLower(filepath.Ext(path)) {
		case ".md", ".markdown":
			if _, err := processMarkdownFile(gc, path); err != nil {
				return fmt.Errorf("process markdown file %s: %w", path, err)
			}
		default:
			log.Debug().Str("path", path).Msgf("skipping %s", path)
		}
		log.Debug().Str("path", path).Msgf("processed file %s", path)
	}
	return nil
}

func generatePostPages(gc *GenerationContext, lang types.Lang) error {
	log.Debug().Msg("start generating post pages")
	postList := make([]*types.Post, 0, len(gc.DataStore.Posts))
	for _, post := range gc.DataStore.Posts {
		postList = append(postList, post)
	}

	sort.Slice(postList, func(i, j int) bool {
		return postList[i].ID < postList[j].ID
	})

	var b bytes.Buffer
	ctx := context.Background()

	for _, post := range postList {
		pm := post.Main.Metadata
		if lang != pm.Language {
			if _, ok := post.Translated[lang]; ok {
				pm = post.Translated[lang].Metadata
			} else {
				continue
			}
		}

		languages := make([]string, 0, len(post.Translated))
		for lang := range post.Translated {
			languages = append(languages, lang)
		}
		sort.Strings(languages)

		path := "/" + lang + post.Path

		log.Debug().Str("path", post.Path).Msgf("generating post page %s", path)

		fp := filepath.Join(distDir, path)
		err := os.MkdirAll(filepath.Dir(fp), 0755)
		if err != nil {
			return err
		}

		ogImagePath := filepath.Join(distDir, "assets", post.ID+"_"+lang+".png")
		err = os.MkdirAll(filepath.Dir(ogImagePath), 0755)
		if err != nil {
			return err
		}

		url := baseURL + "/" + lang + post.Path
		mdSuffix := ".md"
		if strings.HasSuffix(post.Path, "/") {
			mdSuffix = "index.md"
		}

		createdAt := post.CreatedAt
		if !pm.Date.IsZero() {
			createdAt = pm.Date
		}
		updatedAt := post.UpdatedAt
		if updatedAt.IsZero() || updatedAt.Before(createdAt) {
			updatedAt = createdAt
		}

		resolvedCategory := types.ResolveCategory(post.FilePath, post.Main.Metadata.Category, post.Main.Metadata.GoPackage)
		canonicalAuthor := types.CanonicalAuthor(pm.Author)

		meta := &layout.Metadata{
			Language:    lang,
			Title:       pm.Title,
			Description: pm.Description,
			Author:      canonicalAuthor,
			Image:       baseURL + "/assets/" + post.ID + "_" + lang + ".png",
			URL:         url,
			Canonical:   url,
			MarkdownURL: url + mdSuffix,
			BaseURL:     baseURL,
			CreatedAt:   createdAt,
			UpdatedAt:   updatedAt,
			GoPackage:   post.Main.Metadata.GoPackage,
			GoRepoURL:   post.Main.Metadata.GoRepoURL,
			Category:    resolvedCategory,
		}

		alt := &layout.Alternate{
			Default: baseURL + post.Path,
		}
		for _, lang := range languages {
			if lang == types.LangEnglish {
				alt.Versions = append(alt.Versions, layout.KV{
					Key:   lang,
					Value: baseURL + post.Path,
				})
				continue
			}
			alt.Versions = append(alt.Versions, layout.KV{
				Key:   lang,
				Value: baseURL + "/" + lang + post.Path,
			})
		}
		meta.Alternate = alt

		if lang == types.LangEnglish {
			meta.URL = baseURL + post.Path
			meta.Canonical = meta.URL
			meta.MarkdownURL = meta.URL + mdSuffix
		}

		if post.Main.Metadata.Canonical != "" {
			meta.Canonical = post.Main.Metadata.Canonical
		}

		if post.Main.Metadata.LangCanonical != nil &&
			post.Main.Metadata.LangCanonical[lang] != "" {
			meta.Canonical = post.Main.Metadata.LangCanonical[lang]
		}

		if post.Main.Metadata.GoPackage != "" {
			meta.GoImport = fmt.Sprintf("%s git %s", post.Main.Metadata.GoPackage, post.Main.Metadata.GoRepoURL)
		}

		doc := post.Translated[lang]
		if doc == nil && lang == post.Main.Metadata.Language {
			doc = post.Main
		}

		b.Reset()
		err = view.PostPage(meta, doc, coverURL(post)).Render(ctx, &b)
		if err != nil {
			return err
		}

		if strings.HasSuffix(fp, "/") {
			err = os.WriteFile(fp+"index.html", b.Bytes(), 0644)
			if err != nil {
				return err
			}
			err = os.WriteFile(fp+"index.md", []byte(doc.Markdown), 0644)
			if err != nil {
				return err
			}
		} else {
			err = os.WriteFile(fp+".html", b.Bytes(), 0644)
			if err != nil {
				return err
			}
			err = os.WriteFile(fp+".md", []byte(doc.Markdown), 0644)
			if err != nil {
				return err
			}
		}

		if lang == types.LangEnglish {
			err := os.MkdirAll(filepath.Dir(filepath.Join(distDir, post.Path)), 0755)
			if err != nil {
				return err
			}

			fp = filepath.Join(distDir, post.Path)
			if strings.HasSuffix(fp, "/") {
				err = os.WriteFile(fp+"index.html", b.Bytes(), 0644)
				if err != nil {
					return err
				}
				err = os.WriteFile(fp+"index.md", []byte(doc.Markdown), 0644)
				if err != nil {
					return err
				}
			} else {
				err = os.WriteFile(fp+".html", b.Bytes(), 0644)
				if err != nil {
					return err
				}
				err = os.WriteFile(fp+".md", []byte(doc.Markdown), 0644)
				if err != nil {
					return err
				}
			}
		}

		img := ogimage.GenerateImage("GoSuda", pm.Title, pm.Date)
		f, err := os.Create(ogImagePath)
		if err != nil {
			return err
		}

		err = png.Encode(f, img)
		if err != nil {
			err = f.Close()
			if err != nil {
				return err
			}
			return err
		}

		err = f.Close()
		if err != nil {
			return err
		}
	}

	log.Debug().Msg("done generating post pages")
	return nil
}

func generateIndex(gc *GenerationContext, lang types.Lang, gh *home.GitHubStats) error {
	log.Debug().Msg("start generating index")
	var b bytes.Buffer
	ctx := context.Background()

	err := os.MkdirAll(filepath.Join(distDir, lang), 0755)
	if err != nil {
		return err
	}

	meta := &layout.Metadata{
		Language:    lang,
		Title:       "GoSuda | Home",
		Description: "GoSuda is an industry-leading open source working group enabling developers to easily build, prototype, and deploy applications. Our comprehensive suite of tools and frameworks empowers developers to create robust, scalable solutions across various domains.",
		Author:      "GoSuda",
		Image:       baseURL + "/assets/images/ogp_placeholder.png",
		URL:         baseURL + "/",
		Canonical:   baseURL + "/",
		MarkdownURL: baseURL + "/llms.txt",
		BaseURL:     baseURL,
		CreatedAt:   time.Date(2024, 10, 07, 0, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Now().UTC(),
		IsIndex:     true,
	}

	if lang != "en" {
		meta.URL = baseURL + "/" + lang + "/"
		meta.Canonical = baseURL + "/" + lang + "/"
		meta.MarkdownURL = baseURL + "/" + lang + "/llms.txt"
	}

	alt := &layout.Alternate{
		Default: baseURL + "/",
	}
	for _, lang := range types.SupportedLanguages {
		if lang == types.LangEnglish {
			alt.Versions = append(alt.Versions, layout.KV{
				Key:   lang,
				Value: baseURL + "/",
			})
			continue
		}
		alt.Versions = append(alt.Versions, layout.KV{
			Key:   lang,
			Value: baseURL + "/" + lang + "/",
		})
	}
	meta.Alternate = alt

	previews, members, _ := buildPostPreviews(gc, lang)

	stats := home.Stats{GitHub: gh, Articles: len(previews), Languages: len(types.SupportedLanguages)}
	err = view.IndexPage(meta, stats, previews, members).Render(ctx, &b)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(distDir, lang, "index.html"), b.Bytes(), 0644)
	if err != nil {
		return err
	}

	if lang == "en" {
		err = os.WriteFile(filepath.Join(distDir, "index.html"), b.Bytes(), 0644)
		if err != nil {
			return err
		}
	}

	log.Debug().Msg("done generating index")
	return nil
}

func buildPostPreviews(gc *GenerationContext, lang types.Lang) ([]*home.PostPreview, []home.MemberSummary, map[string][]*home.PostPreview) {
	var posts []*types.Post
	for _, post := range gc.DataStore.Posts {
		if post.Main.Metadata.Hidden {
			continue
		}
		posts = append(posts, post)
	}
	sort.Slice(posts, func(i, j int) bool {
		if !posts[i].Main.Metadata.Date.Equal(posts[j].Main.Metadata.Date) {
			return posts[i].Main.Metadata.Date.After(posts[j].Main.Metadata.Date)
		}
		return posts[i].Path < posts[j].Path
	})

	previews := make([]*home.PostPreview, 0, len(posts))
	byMember := make(map[string][]*home.PostPreview)
	memberNames := make(map[string]string)

	for _, post := range posts {
		pm := post.Main.Metadata
		if lang != pm.Language {
			if doc, ok := post.Translated[lang]; ok && doc != nil {
				pm = doc.Metadata
			} else {
				continue
			}
		}

		postPath := post.Path
		if lang != types.LangEnglish {
			postPath = "/" + lang + post.Path
		}

		author := types.CanonicalAuthor(pm.Author)
		memberSlug := types.MemberSlug(author)
		category := types.ResolveCategory(post.FilePath, post.Main.Metadata.Category, post.Main.Metadata.GoPackage)

		preview := &home.PostPreview{
			Title:       pm.Title,
			Author:      author,
			MemberSlug:  memberSlug,
			Description: pm.Description,
			Date:        pm.Date,
			URL:         postPath,
			Path:        post.Path,
			Cover:       coverURL(post),
			Category:    category,
		}
		previews = append(previews, preview)

		if memberSlug != "" {
			byMember[memberSlug] = append(byMember[memberSlug], preview)
			if _, exists := memberNames[memberSlug]; !exists {
				memberNames[memberSlug] = author
			}
		}
	}

	members := make([]home.MemberSummary, 0, len(byMember))
	for slug, list := range byMember {
		members = append(members, home.MemberSummary{
			Slug:  slug,
			Name:  memberNames[slug],
			URL:   types.MemberSpacePath(lang, slug),
			Count: len(list),
		})
	}
	sort.Slice(members, func(i, j int) bool {
		if members[i].Count != members[j].Count {
			return members[i].Count > members[j].Count
		}
		li, lj := strings.ToLower(members[i].Name), strings.ToLower(members[j].Name)
		if li != lj {
			return li < lj
		}
		return members[i].Slug < members[j].Slug
	})

	return previews, members, byMember
}

func memberLanguages(gc *GenerationContext, memberSlug string) []types.Lang {
	langSet := make(map[types.Lang]struct{})
	for _, post := range gc.DataStore.Posts {
		if post.Main == nil || post.Main.Metadata.Hidden {
			continue
		}
		if types.MemberSlug(post.Main.Metadata.Author) != memberSlug {
			continue
		}
		if post.Main.Metadata.Language != "" {
			langSet[post.Main.Metadata.Language] = struct{}{}
		}
		for l, doc := range post.Translated {
			if doc != nil {
				langSet[l] = struct{}{}
			}
		}
	}
	var langs []types.Lang
	for _, l := range types.SupportedLanguages {
		if _, ok := langSet[l]; ok {
			langs = append(langs, l)
		}
	}
	return langs
}

func generateMemberPages(gc *GenerationContext, lang types.Lang) error {
	_, members, byMember := buildPostPreviews(gc, lang)
	if len(members) == 0 {
		return nil
	}

	var b bytes.Buffer
	ctx := context.Background()

	for _, member := range members {
		posts := byMember[member.Slug]
		if len(posts) == 0 {
			continue
		}

		pagePath := types.MemberSpacePath(lang, member.Slug)
		fullURL := baseURL + pagePath

		alt := &layout.Alternate{
			Default: baseURL + types.MemberSpacePath(types.LangEnglish, member.Slug),
		}
		for _, l := range memberLanguages(gc, member.Slug) {
			alt.Versions = append(alt.Versions, layout.KV{
				Key:   l,
				Value: baseURL + types.MemberSpacePath(l, member.Slug),
			})
		}

		meta := &layout.Metadata{
			Language:     lang,
			Title:        fmt.Sprintf("%s | GoSuda", member.Name),
			Description:  fmt.Sprintf("Articles and open source projects written by %s on GoSuda.", member.Name),
			Author:       member.Name,
			Image:        baseURL + "/assets/images/ogp_placeholder.png",
			URL:          fullURL,
			Canonical:    fullURL,
			BaseURL:      baseURL,
			CreatedAt:    posts[len(posts)-1].Date,
			UpdatedAt:    posts[0].Date,
			IsCollection: true,
			Alternate:    alt,
		}

		b.Reset()
		if err := view.MemberPage(meta, member, members, posts).Render(ctx, &b); err != nil {
			return err
		}

		langOut := filepath.Join(distDir, lang, "members", member.Slug+".html")
		if err := os.MkdirAll(filepath.Dir(langOut), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(langOut, b.Bytes(), 0644); err != nil {
			return err
		}

		if lang == types.LangEnglish {
			rootOut := filepath.Join(distDir, "members", member.Slug+".html")
			if err := os.MkdirAll(filepath.Dir(rootOut), 0755); err != nil {
				return err
			}
			if err := os.WriteFile(rootOut, b.Bytes(), 0644); err != nil {
				return err
			}
		}
	}

	return nil
}

// coverURL returns the post's own cover, then a category cover, then the mascot cover.
// Covers live at public/assets/covers/<markdown file name>.webp and category-<slug>.webp so adding one never touches the markdown.
func coverURL(post *types.Post) string {
	own := strings.TrimSuffix(filepath.Base(post.FilePath), filepath.Ext(post.FilePath)) + ".webp"
	resolved := types.ResolveCategory(post.FilePath, post.Main.Metadata.Category, post.Main.Metadata.GoPackage)
	raw := strings.ToLower(strings.TrimSpace(post.Main.Metadata.Category))

	candidates := []string{own}
	if resolved != "" {
		candidates = append(candidates, "category-"+resolved+".webp")
	}
	if raw != "" && raw != resolved {
		candidates = append(candidates, "category-"+raw+".webp")
	}
	switch resolved {
	case types.CategoryOpenSource:
		candidates = append(candidates, "category-network.webp")
	case types.CategoryGo:
		candidates = append(candidates, "category-language.webp")
	}

	for _, name := range candidates {
		if _, err := os.Stat(filepath.Join(publicDir, "assets", "covers", name)); err == nil {
			return "/assets/covers/" + name
		}
	}
	return "/assets/covers/default.webp"
}
