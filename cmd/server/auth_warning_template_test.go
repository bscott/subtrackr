package main

import (
	"bytes"
	"testing"

	"subtrackr/internal/i18n"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Pages warn while no login protects them, and say nothing once one does.
func TestAuthWarningShowsOnlyWhileLoginIsOff(t *testing.T) {
	t.Chdir("../..")
	catalog := i18n.NewCatalog()
	require.NoError(t, catalog.LoadDir("web/locales"))

	for _, tt := range []struct {
		name     string
		loginOff bool
		lang     string
		want     string
	}{
		{"off, English", true, "en", "Login is off."},
		{"off, German", true, "de", "Die Anmeldung ist deaktiviert."},
		{"on", false, "en", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			loginOff := tt.loginOff
			tmpl := loadTemplates(catalog, func() bool { return loginOff })
			var out bytes.Buffer
			require.NoError(t, tmpl.ExecuteTemplate(&out, "auth-warning", map[string]any{"Lang": tt.lang}))
			if tt.want == "" {
				assert.Empty(t, bytes.TrimSpace(out.Bytes()))
				return
			}
			assert.Contains(t, out.String(), tt.want)
			assert.Contains(t, out.String(), `href="/settings#security"`)
		})
	}

}
