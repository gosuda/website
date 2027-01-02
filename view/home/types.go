package home

import (
	"time"

	"gosuda.org/website/internal/types"
)

type PostPreview struct {
	Title       string
	Author      string
	MemberSlug  string
	Description string
	Date        time.Time
	URL         string
	Path        string
	Cover       string
	Category    string
}

type MemberSummary struct {
	Slug    string
	Name    string
	Bio     string
	Avatar  string
	URL     string
	Count   int
	Profile *types.Profile
}

type Category = types.Category

// Categories is the display order of the top-level home filter.
var Categories = types.Categories

func CategoryLabel(slug string) string {
	return types.CategoryLabel(slug)
}

type Repo struct {
	Name        string
	Description string
	URL         string
	Language    string
	Stars       int
}

// GitHubStats is nil when the GitHub API could not be reached at build time.
type GitHubStats struct {
	RepoCount int
	StarCount int
	Repos     []Repo // sorted by stars, descending
}

type Stats struct {
	GitHub    *GitHubStats
	Articles  int
	Languages int
}
