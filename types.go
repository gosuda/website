package main

import (
	"fmt"

	"gosuda.org/website/internal/types"
)

const (
	rootDir         = "root"
	translationsDir = "translations"
	publicDir       = "public"
	distDir         = "dist"
	dbFile          = "zdata/data.json.zstd"
	baseURL         = "https://gosuda.org"
)

var (
	ErrInvalidMarkdown = fmt.Errorf("invalid markdown file")
)

type TranslationJob struct {
	Post *types.Post
	Lang types.Lang
}

type GenerationContext struct {
	DataStore       *DataStore
	UsedPosts       map[string]struct{}
	PathMap         map[string]string
	TranslationJobs []TranslationJob
	AuthorDir       *types.AuthorDirectory
}

func (gc *GenerationContext) authorDir() *types.AuthorDirectory {
	if gc != nil && gc.AuthorDir != nil {
		return gc.AuthorDir
	}
	return types.DefaultAuthorDirectory()
}

type DataStore struct {
	Posts map[string]*types.Post `json:"posts"`
}
