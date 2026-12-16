package handlers

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"subtrackr/internal/i18n"
	"subtrackr/internal/models"
	"subtrackr/internal/repository"
	"subtrackr/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newAuthWarningTestRouter(t *testing.T) (*gin.Engine, *service.SettingsService) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Settings{}))
	settings := service.NewSettingsService(repository.NewSettingsRepository(db))
	handler := NewSettingsHandler(settings, i18n.NewCatalog())
	router := gin.New()
	router.SetFuncMap(template.FuncMap{"t": func(_ interface{}, key string) string { return key }})
	router.LoadHTMLFiles(filepath.Join(repoRoot(t), "templates", "auth-message.html"))
	router.POST("/api/settings/auth-warning", handler.SetAuthWarning)
	router.POST("/api/settings/auth/disable", handler.DisableAuth)
	router.POST("/api/settings/auth/oidc", handler.SaveOIDCSettings)
	return router, settings
}

func postAuthWarning(router *gin.Engine, body string) *httptest.ResponseRecorder {
	return post(router, "/api/settings/auth-warning", body, true)
}

func post(router *gin.Engine, path, body string, fromSubTrackr bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if fromSubTrackr {
		req.Header.Set("HX-Request", "true")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// The warning is on until the user turns it off, and can be turned back on.
func TestSetAuthWarning_TurnsOffAndOn(t *testing.T) {
	router, settings := newAuthWarningTestRouter(t)
	assert.True(t, settings.IsAuthWarningEnabled(), "on by default")

	rec := postAuthWarning(router, "enabled=false")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"enabled":false}`, rec.Body.String())
	assert.False(t, settings.IsAuthWarningEnabled())

	rec = postAuthWarning(router, "enabled=true")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.True(t, settings.IsAuthWarningEnabled())
}

// Anything other than true or false is refused and changes nothing.
func TestSetAuthWarning_RejectsOtherValues(t *testing.T) {
	router, settings := newAuthWarningTestRouter(t)
	for _, body := range []string{"", "enabled=", "enabled=no", "enabled=0", "enabled=TRUE"} {
		rec := postAuthWarning(router, body)
		assert.Equal(t, http.StatusBadRequest, rec.Code, body)
	}
	assert.True(t, settings.IsAuthWarningEnabled())
}

// A plain form posted from another site carries no HX-Request header, so it
// can't turn the warning off.
func TestSetAuthWarning_RefusesRequestsFromOtherSites(t *testing.T) {
	router, settings := newAuthWarningTestRouter(t)
	rec := post(router, "/api/settings/auth-warning", "enabled=false", false)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.True(t, settings.IsAuthWarningEnabled())
}

// "Don't show again" applies to one period without login. Turning login off
// again brings the warning back; saving while login is already off doesn't.
func TestTurningLoginOffBringsTheWarningBack(t *testing.T) {
	t.Run("local login", func(t *testing.T) {
		router, settings := newAuthWarningTestRouter(t)
		require.NoError(t, settings.SetupAuth("admin", "correct horse battery"))
		require.NoError(t, settings.SetAuthWarningEnabled(false))

		rec := post(router, "/api/settings/auth/disable", "", true)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.True(t, settings.IsAuthWarningEnabled())
	})

	t.Run("OIDC", func(t *testing.T) {
		router, settings := newAuthWarningTestRouter(t)
		require.NoError(t, settings.SaveOIDCConfig(&models.OIDCConfig{
			Enabled: true, DisplayName: "SSO", IssuerURL: "https://id.example.com",
			ClientID: "subtrackr", ClientSecret: "secret", Scopes: []string{"openid", "profile", "email"},
		}))
		require.True(t, settings.IsAnyAuthEnabled())
		require.NoError(t, settings.SetAuthWarningEnabled(false))

		form := url.Values{"issuer_url": {"https://id.example.com"}, "client_id": {"subtrackr"}}
		rec := post(router, "/api/settings/auth/oidc", form.Encode(), true)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.False(t, settings.IsAnyAuthEnabled())
		assert.True(t, settings.IsAuthWarningEnabled())
	})

	t.Run("login was already off", func(t *testing.T) {
		router, settings := newAuthWarningTestRouter(t)
		require.NoError(t, settings.SetAuthWarningEnabled(false))

		rec := post(router, "/api/settings/auth/disable", "", true)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.False(t, settings.IsAuthWarningEnabled(), "the choice stands while login stays off")
	})
}
