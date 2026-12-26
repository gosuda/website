package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog/log"
	"gosuda.org/website/internal/markdown"
	"gosuda.org/website/internal/types"
)

// translationFilePath maps a post source path (e.g. root/blog/post.md) and language
// to its layered raw translation file path (e.g. translations/ko/blog/post.md).
func translationFilePath(baseDir, postFilePath string, lang types.Lang) string {
	cleaned := filepath.ToSlash(filepath.Clean(postFilePath))
	rel := strings.TrimPrefix(cleaned, rootDir+"/")
	return filepath.Join(baseDir, string(lang), filepath.FromSlash(rel))
}

// writeTranslationFile writes a translated document's markdown to translations/<lang>/<relpath>.
func writeTranslationFile(baseDir, postFilePath string, lang types.Lang, content string) error {
	target := translationFilePath(baseDir, postFilePath, lang)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	return os.WriteFile(target, []byte(content), 0644)
}

// removeLegacyTranslationFiles deletes legacy language raw translation files for a post.
func removeLegacyTranslationFiles(baseDir, postFilePath string) {
	for _, lang := range types.LegacyLanguages {
		target := translationFilePath(baseDir, postFilePath, lang)
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Warn().Err(err).Str("path", target).Msg("failed to remove legacy translation file")
		}
	}
}

// pruneLegacyTranslations removes legacy language translations from memory and disk
// when a post's source content has changed.
func pruneLegacyTranslations(baseDir string, post *types.Post) int {
	removed := 0
	for _, lang := range types.LegacyLanguages {
		if post.Main != nil && lang == post.Main.Metadata.Language {
			continue
		}
		if post.Translated != nil {
			if _, ok := post.Translated[string(lang)]; ok {
				delete(post.Translated, string(lang))
				removed++
			}
		}
	}
	if baseDir != "" && post.FilePath != "" {
		removeLegacyTranslationFiles(baseDir, post.FilePath)
	}
	return removed
}

// exportTranslationsToDir writes all non-main translations from the datastore into raw files.
func exportTranslationsToDir(ds *DataStore, baseDir string) (int, error) {
	count := 0
	for _, post := range ds.Posts {
		if post.Main == nil || post.FilePath == "" {
			continue
		}
		mainLang := post.Main.Metadata.Language
		for lang, doc := range post.Translated {
			if lang == mainLang || doc == nil || doc.Markdown == "" {
				continue
			}
			if err := writeTranslationFile(baseDir, post.FilePath, lang, doc.Markdown); err != nil {
				return count, err
			}
			count++
		}
	}
	return count, nil
}

// syncTranslationsFromDir performs a one-way sync from raw translation files into the datastore.
// Raw files on disk always take precedence over existing database entries.
func syncTranslationsFromDir(ds *DataStore, baseDir string) (int, error) {
	updated := 0
	for _, post := range ds.Posts {
		if post.Main == nil || post.FilePath == "" {
			continue
		}
		if post.Translated == nil {
			post.Translated = make(map[string]*types.Document)
		}
		mainLang := post.Main.Metadata.Language
		for _, lang := range types.AllLanguages() {
			if lang == mainLang {
				continue
			}
			target := translationFilePath(baseDir, post.FilePath, lang)
			data, err := os.ReadFile(target)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return updated, err
			}
			normalized := strings.ReplaceAll(string(data), "\r\n", "\n")
			if existing, ok := post.Translated[string(lang)]; ok && existing != nil && existing.Markdown == normalized {
				continue
			}
			doc, err := markdown.ParseMarkdown(normalized)
			if err != nil {
				log.Error().Err(err).Str("path", target).Str("lang", string(lang)).Msg("failed to parse raw translation file")
				return updated, err
			}
			post.Translated[string(lang)] = doc
			updated++
		}
	}
	return updated, nil
}
