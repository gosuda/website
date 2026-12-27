package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog/log"
	"gosuda.org/website/internal/types"
	"gosuda.org/website/view"
	"gosuda.org/website/view/layout"
)

func generateMemberPages(gc *GenerationContext) error {
	return generateMembers(gc.DataStore.Posts, os.DirFS(rootDir), distDir, baseURL)
}

func generateMembers(posts map[string]*types.Post, source fs.FS, outDir string, siteBaseURL string) error {
	log.Debug().Msg("start generating member pages")

	members, err := types.LoadMembers(source)
	if err != nil {
		return fmt.Errorf("load members: %w", err)
	}
	ctx := context.Background()
	var b bytes.Buffer
	for _, lang := range types.SupportedLanguages {
		localized := make([]types.Member, len(members))
		for i, m := range members {
			localized[i] = m.Localized(lang)
		}

		dirPath := "/members/"
		meta := &layout.Metadata{
			Language:          lang,
			Title:             "GoSuda | Members",
			Description:       "GoSuda member profiles, with their writing, projects, and talks.",
			Author:            "GoSuda",
			Image:             siteBaseURL + "/assets/images/ogp_placeholder.png",
			URL:               memberPageURL(siteBaseURL, lang, dirPath),
			Canonical:         memberPageURL(siteBaseURL, lang, dirPath),
			BaseURL:           siteBaseURL,
			IsMemberDirectory: true,
			Alternate:         memberAlternate(siteBaseURL, dirPath),
		}
		b.Reset()
		if err := view.MembersPage(meta, localized).Render(ctx, &b); err != nil {
			return err
		}
		if err := writeMemberPage(outDir, lang, dirPath, b.Bytes()); err != nil {
			return err
		}

		for i, m := range members {
			path := "/members/" + m.Handle + "/"
			profile := localized[i]
			pmeta := memberProfileMetadata(profile, lang, path, siteBaseURL)
			b.Reset()
			if err := view.MemberPage(pmeta, profile, m.Writing(posts, lang)).Render(ctx, &b); err != nil {
				return err
			}
			if err := writeMemberPage(outDir, lang, path, b.Bytes()); err != nil {
				return err
			}
		}
	}

	log.Debug().Msg("done generating member pages")
	return nil
}

func memberProfileMetadata(profile types.Member, lang types.Lang, path string, siteBaseURL string) *layout.Metadata {
	url := memberPageURL(siteBaseURL, lang, path)
	displayName := profile.Name
	title := displayName + " | GoSuda"
	description := profile.Bio
	if description == "" {
		description = displayName + " is a GoSuda member."
	}
	image := ""
	switch {
	case strings.HasPrefix(profile.Avatar, "/"):
		image = siteBaseURL + profile.Avatar
	case profile.Avatar != "":
		image = profile.Avatar
	}
	return &layout.Metadata{
		Language:     lang,
		Title:        title,
		Description:  description,
		Author:       displayName,
		Image:        image,
		URL:          url,
		Canonical:    url,
		BaseURL:      siteBaseURL,
		MemberHandle: profile.Handle,
		Alternate:    memberAlternate(siteBaseURL, path),
	}
}

func memberPageURL(siteBaseURL string, lang types.Lang, path string) string {
	if lang == types.LangEnglish {
		return siteBaseURL + path
	}
	return siteBaseURL + "/" + lang + path
}

func memberAlternate(siteBaseURL string, path string) *layout.Alternate {
	alt := &layout.Alternate{Default: siteBaseURL + path}
	for _, lang := range types.SupportedLanguages {
		alt.Versions = append(alt.Versions, layout.KV{
			Key:   lang,
			Value: memberPageURL(siteBaseURL, lang, path),
		})
	}
	return alt
}

func writeMemberPage(outDir string, lang types.Lang, path string, html []byte) error {
	rel := strings.Trim(path, "/")
	dirs := []string{filepath.Join(outDir, string(lang), filepath.FromSlash(rel))}
	if lang == types.LangEnglish {
		dirs = append(dirs, filepath.Join(outDir, filepath.FromSlash(rel)))
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), html, 0644); err != nil {
			return err
		}
	}
	return nil
}
