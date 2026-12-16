package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Pages load every script and stylesheet from SubTrackr itself (#174): a page
// that depends on an outside host renders unstyled or broken when that host is
// blocked or unreachable.
func TestTemplatesLoadNoOutsideAssets(t *testing.T) {
	t.Chdir("../..")
	files, err := filepath.Glob("templates/*.html")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	fullPage := regexp.MustCompile(`<head[\s>]`)
	outside := regexp.MustCompile(`<(?:script|link)\b[^>]*\b(?:src|href)="(?:https?:)?//`)
	for _, file := range files {
		contents, err := os.ReadFile(file)
		require.NoError(t, err)
		page := string(contents)
		assert.Empty(t, outside.FindAllString(page, -1), "%s loads an asset from another host", file)
		assert.NotContains(t, page, "tailwind.config", "%s configures the Tailwind CDN build", file)
		if fullPage.MatchString(page) {
			assert.Contains(t, page, `<link rel="stylesheet" href="/static/css/tailwind.css">`, "%s does not load the built stylesheet", file)
		}
	}
}

// The built stylesheet ships in the repository and the image, carries the
// project colours and class-based dark mode, and is not the empty output of a
// misconfigured content scan.
func TestBuiltTailwindStylesheet(t *testing.T) {
	t.Chdir("../..")
	css, err := os.ReadFile("web/static/css/tailwind.css")
	require.NoError(t, err, "run npm run build:css")
	for _, rule := range []string{".bg-primary{", ".dark\\:bg-gray-900:is(.dark *)", ".md\\:flex{", ".hidden{", ".w-4{"} {
		assert.Contains(t, string(css), rule)
	}
}
