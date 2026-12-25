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
