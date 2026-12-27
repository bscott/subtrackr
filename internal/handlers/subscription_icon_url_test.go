package handlers

import (
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subtrackr/internal/models"
	"subtrackr/internal/service"
)

const customIcon = "/static/logos/example.png"

func automaticIcon(t *testing.T, websiteURL string) string {
	t.Helper()
	icon, err := service.NewLogoService().FetchLogoFromURL(websiteURL)
	require.NoError(t, err)
	return icon
}

func updateIconForm(t *testing.T, router *gin.Engine, subs *service.SubscriptionService, id uint, values url.Values) *models.Subscription {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/subscriptions/%d", id), strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Less(t, rec.Code, 300, "body: %s", rec.Body.String())
	stored, err := subs.GetByID(id)
	require.NoError(t, err)
	return stored
}

func TestSubscriptionForm_IconURL(t *testing.T) {
	handler, router, subs := newContractDetailsHandler(t)
	router.SetHTMLTemplate(template.Must(template.New("subscription-form.html").Funcs(template.FuncMap{
		"t": func(_ interface{}, key string) string { return key },
	}).ParseFiles("../../templates/subscription-form.html")))
	router.GET("/form/subscription", handler.GetSubscriptionForm)
	router.GET("/form/subscription/:id", handler.GetSubscriptionForm)

	iconInput := func(path string) string {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code)
		_, after, found := strings.Cut(rec.Body.String(), `id="icon_url"`)
		require.True(t, found, "the form has an icon_url field")
		input, _, _ := strings.Cut(after, ">")
		return input
	}

	automatic := createViaForm(t, router, "url=https://example.com")
	custom := createViaForm(t, router, "url=https://example.com&icon_url=+"+url.QueryEscape(customIcon)+"+")
	assert.Equal(t, automaticIcon(t, "https://example.com"), automatic.IconURL)
	assert.Equal(t, customIcon, custom.IconURL, "surrounding whitespace is trimmed")

	assert.Contains(t, iconInput("/form/subscription"), `value=""`)
	assert.Contains(t, iconInput(fmt.Sprintf("/form/subscription/%d", automatic.ID)), `value=""`,
		"an automatic icon is not offered as a custom one")
	assert.Contains(t, iconInput(fmt.Sprintf("/form/subscription/%d", custom.ID)), `value="`+customIcon+`"`)

	// The MCP server changes the URL without looking the icon up again.
	automatic.URL = "https://example.org"
	stale, err := subs.Update(automatic.ID, &automatic)
	require.NoError(t, err)
	require.Equal(t, automaticIcon(t, "https://example.com"), stale.IconURL)
	assert.Contains(t, iconInput(fmt.Sprintf("/form/subscription/%d", stale.ID)), `value=""`,
		"the automatic icon of a former URL is not offered as a custom one")

	stored, err := subs.GetByID(custom.ID)
	require.NoError(t, err)
	assert.Equal(t, customIcon, stored.IconURL)
}

func TestUpdateSubscription_IconURL(t *testing.T) {
	const oldURL, newURL = "https://example.com", "https://example.org"
	tests := []struct {
		name        string
		startIcon   string
		form        url.Values
		wantIconURL string
	}{
		{"empty field follows a new URL", "", url.Values{"url": {newURL}, "icon_url": {""}}, automaticIcon(t, newURL)},
		{"custom icon survives a new URL", customIcon, url.Values{"url": {newURL}, "icon_url": {customIcon}}, customIcon},
		{"custom icon replaces the automatic one", "", url.Values{"url": {oldURL}, "icon_url": {customIcon}}, customIcon},
		{"emptied field returns to the automatic icon", customIcon, url.Values{"url": {oldURL}, "icon_url": {""}}, automaticIcon(t, oldURL)},
		{"emptied field without a URL removes the icon", customIcon, url.Values{"url": {""}, "icon_url": {""}}, ""},
		{"request without the field keeps the icon", customIcon, url.Values{"notes": {"x"}}, customIcon},
		{"request with only a new URL looks the icon up", customIcon, url.Values{"url": {newURL}}, automaticIcon(t, newURL)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, router, subs := newContractDetailsHandler(t)
			created := createViaForm(t, router, "url="+oldURL+"&icon_url="+url.QueryEscape(tt.startIcon))
			updated := updateIconForm(t, router, subs, created.ID, tt.form)
			assert.Equal(t, tt.wantIconURL, updated.IconURL)
		})
	}
}

func TestSubscriptionIconURL_InvalidValuesAreRejected(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	router.SetHTMLTemplate(template.Must(template.New("form-errors.html").Parse(`{{.Error}}`)))
	created := createViaForm(t, router, "icon_url="+url.QueryEscape(customIcon))
	paths := map[string]string{
		http.MethodPost: "/api/subscriptions",
		http.MethodPut:  fmt.Sprintf("/api/subscriptions/%d", created.ID),
	}
	for _, invalid := range []string{
		"logo.png", "static/logo.png", "example.com/logo.png", "javascript:alert(1)", "data:image/png;base64,AAAA",
		"ftp://example.com/logo.png", "//example.com/logo.png", `/\example.com/logo.png`, "/\t/example.com/logo.png",
		"https://", "https:logo.png", "https://exa mple.com/logo.png",
	} {
		for method, path := range paths {
			values := url.Values{"name": {"S"}, "cost": {"5"}, "notes": {"changed"}, "icon_url": {invalid}}
			req := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("HX-Request", "true")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusBadRequest, rec.Code, "%s %q", method, invalid)
			assert.Equal(t, "#form-errors", rec.Header().Get("HX-Retarget"), "%s %q", method, invalid)
			assert.Contains(t, rec.Body.String(), "Icon URL must start with", "%s %q", method, invalid)
		}
	}
	all, err := subs.GetAll()
	require.NoError(t, err)
	require.Len(t, all, 1, "a rejected create stores nothing")
	assert.Equal(t, customIcon, all[0].IconURL)
	assert.Empty(t, all[0].Notes, "a rejected update changes nothing")
}

func TestSubscriptionIconURL_ValidValuesAreStored(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	created := createViaForm(t, router, "")
	for _, valid := range []string{
		"http://example.com/logo.png", "https://example.com:8443/logo.png?v=2", "HTTPS://example.com/logo.png",
		"/static/logos/example.png", "/static/logos/my logo.png",
	} {
		updated := updateIconForm(t, router, subs, created.ID, url.Values{"icon_url": {valid}})
		assert.Equal(t, valid, updated.IconURL)
	}
}

func TestUpdateSubscription_KeepsIconStoredBeforeValidation(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	created := createViaForm(t, router, "")
	created.IconURL = "logo.png"
	_, err := subs.Update(created.ID, &created)
	require.NoError(t, err)

	updated := updateIconForm(t, router, subs, created.ID, url.Values{"notes": {"changed"}, "icon_url": {"logo.png"}})
	assert.Equal(t, "changed", updated.Notes, "an unchanged icon does not block other edits")
	assert.Equal(t, "logo.png", updated.IconURL)
}
