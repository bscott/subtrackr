package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"subtrackr/internal/i18n"
	"subtrackr/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The form's cancel-by explanation is rendered for the values being edited,
// before they are saved, and nothing is stored.
func TestPreviewToCancelFollowsUnsavedValues(t *testing.T) {
	server := newAPIServer(t)
	t.Chdir("../..")
	catalog := i18n.NewCatalog()
	require.NoError(t, catalog.LoadDir("web/locales"))
	server.router.SetHTMLTemplate(loadTemplates(catalog, nil))

	day := func(days int) time.Time { return time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, days) }
	iso := func(d time.Time) string { return d.Format("2006-01-02") }
	us := func(d time.Time) string { return d.Format("01/02/2006") }
	preview := func(form url.Values) string {
		t.Helper()
		form.Set("to_cancel", "true")
		request := httptest.NewRequest(http.MethodPost, "/form/subscription/to-cancel-preview", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		return response.Body.String()
	}

	renewal, term := day(40), day(400)
	html := preview(url.Values{"status": {"Active"}, "schedule": {"Monthly"}, "renewal_date": {iso(renewal)}, "cancellation_notice_days": {"10"}})
	assert.Contains(t, html, "Cancel by "+us(renewal.AddDate(0, 0, -10))+".")
	assert.Contains(t, html, "That is 10 days before the renewal on "+us(renewal))

	html = preview(url.Values{"status": {"Active"}, "schedule": {"Monthly"}, "renewal_date": {iso(renewal)},
		"cancellation_notice_days": {"30"}, "minimum_term_end": {iso(term)}})
	assert.Contains(t, html, "Cancel by "+us(term.AddDate(0, 0, -30))+".")
	assert.Contains(t, html, "minimum term ends on "+us(term))

	// A notice period longer than the time left: the deadline has passed.
	html = preview(url.Values{"status": {"Active"}, "schedule": {"Monthly"}, "renewal_date": {iso(day(5))}, "cancellation_notice_days": {"30"}})
	assert.Contains(t, html, "data-to-cancel-missed")

	html = preview(url.Values{"status": {"Paused"}, "schedule": {"Monthly"}})
	assert.Contains(t, html, "data-to-cancel-no-deadline")
	assert.Contains(t, html, "data-to-cancel-paused")

	// A new active subscription without a renewal date gets one when saved, so
	// the preview counts down to that date.
	html = preview(url.Values{"status": {"Active"}, "schedule": {"Monthly"}})
	assert.Contains(t, html, "data-to-cancel-deadline")

	// Odd input is shown as best it can be rather than refused.
	html = preview(url.Values{"status": {"active"}, "schedule": {""}, "minimum_term_end": {"not-a-date"}, "cancellation_notice_days": {"x"}})
	assert.NotContains(t, html, "minimum term")

	var count int64
	require.NoError(t, server.db.Table("subscriptions").Count(&count).Error)
	assert.Zero(t, count, "a preview stores nothing")
}

// An edit previews with the subscription's stored date calculation, which
// differs from the default near the end of a month.
func TestPreviewToCancelUsesStoredDateCalculation(t *testing.T) {
	server := newAPIServer(t)
	t.Chdir("../..")
	catalog := i18n.NewCatalog()
	require.NoError(t, catalog.LoadDir("web/locales"))
	server.router.SetHTMLTemplate(loadTemplates(catalog, nil))

	start := time.Date(2025, 1, 31, 0, 0, 0, 0, time.UTC)
	nextRenewal := func(version int) time.Time {
		sub := models.Subscription{Status: "Active", Schedule: "Monthly", ScheduleInterval: 1, StartDate: &start, DateCalculationVersion: version}
		sub.FillRenewalDateForPreview(time.Now())
		require.NotNil(t, sub.RenewalDate)
		return *sub.RenewalDate
	}
	v1, v2 := nextRenewal(1), nextRenewal(2)
	if v1.Equal(v2) {
		t.Skip("the two calculations agree this month")
	}

	category := models.Category{Name: "Health"}
	require.NoError(t, server.db.Create(&category).Error)
	stored := models.Subscription{Name: "Gym", Cost: 30, CategoryID: category.ID, Schedule: "Monthly", ScheduleInterval: 1, Status: "Paused", StartDate: &start, DateCalculationVersion: 2}
	require.NoError(t, server.db.Create(&stored).Error)

	preview := func(extra url.Values) string {
		form := url.Values{"status": {"Active"}, "schedule": {"Monthly"}, "schedule_interval": {"1"},
			"start_date": {"2025-01-31"}, "to_cancel": {"true"}}
		for k, v := range extra {
			form[k] = v
		}
		request := httptest.NewRequest(http.MethodPost, "/form/subscription/to-cancel-preview", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		return response.Body.String()
	}
	assert.Contains(t, preview(nil), "Cancel by "+v1.Format("01/02/2006")+".", "a new subscription uses the default")
	assert.Contains(t, preview(url.Values{"subscription_id": {strconv.Itoa(int(stored.ID))}}), "Cancel by "+v2.Format("01/02/2006")+".")
}
