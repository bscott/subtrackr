package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"subtrackr/internal/i18n"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Pages warn while no login protects them and the warning is on, and say
// nothing otherwise. main decides; here the decision is passed in.
func TestAuthWarningShowsOnlyWhenWanted(t *testing.T) {
	t.Chdir("../..")
	catalog := i18n.NewCatalog()
	require.NoError(t, catalog.LoadDir("web/locales"))

	for _, tt := range []struct {
		name string
		show bool
		lang string
		want string
	}{
		{"off, English", true, "en", "Login is off."},
		{"off, German", true, "de", "Die Anmeldung ist deaktiviert."},
		{"login on or warning turned off", false, "en", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			show := tt.show
			tmpl := loadTemplates(catalog, func() bool { return show })
			var out bytes.Buffer
			require.NoError(t, tmpl.ExecuteTemplate(&out, "auth-warning", map[string]any{"Lang": tt.lang}))
			if tt.want == "" {
				assert.Empty(t, bytes.TrimSpace(out.Bytes()))
				return
			}
			assert.Contains(t, out.String(), tt.want)
			assert.Contains(t, out.String(), `href="/settings#security"`)
			assert.Contains(t, out.String(), "data-auth-warning-off", "offers turning it off for good")
		})
	}

}

// The banner shows on the dashboard and Settings only; the other pages stay
// quiet so it doesn't follow you around the app.
func TestAuthWarningOnlyOnDashboardAndSettings(t *testing.T) {
	t.Chdir("../..")
	files, err := filepath.Glob("templates/*.html")
	require.NoError(t, err)
	var with []string
	for _, file := range files {
		contents, err := os.ReadFile(file)
		require.NoError(t, err)
		if strings.Contains(string(contents), `{{template "auth-warning" .}}`) {
			with = append(with, filepath.Base(file))
		}
	}
	assert.ElementsMatch(t, []string{"dashboard.html", "settings.html"}, with)
}
