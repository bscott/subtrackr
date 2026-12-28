package handlers

import (
	"cmp"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"subtrackr/internal/i18n"
	"subtrackr/internal/models"
	"subtrackr/internal/service"
	"subtrackr/internal/sortorder"
	"subtrackr/internal/version"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

// SubscriptionWithConversion represents a subscription with currency conversion info
type SubscriptionWithConversion struct {
	*models.Subscription
	ConvertedCost         float64   `json:"converted_cost"`
	ConvertedAnnualCost   float64   `json:"converted_annual_cost"`
	ConvertedMonthlyCost  float64   `json:"converted_monthly_cost"`
	ConvertedShareCost    float64   `json:"converted_share_cost"` // Per-period cost in display currency, after share split
	DisplayCurrency       string    `json:"display_currency"`
	DisplayCurrencySymbol string    `json:"display_currency_symbol"`
	ShowConversion        bool      `json:"show_conversion"`
	ConversionRateDate    time.Time `json:"conversion_rate_date"`
	ConversionRateStale   bool      `json:"conversion_rate_stale"`
	// RateSourceName and RateSourceURL attribute the conversion in the UI.
	RateSourceName string `json:"-"`
	RateSourceURL  string `json:"-"`
}

type SubscriptionHandler struct {
	service         *service.SubscriptionService
	settingsService *service.SettingsService
	currencyService *service.CurrencyService
	notifier        *service.NotificationDispatcher
	logoService     *service.LogoService
	categoryService *service.CategoryService
	tagService      *service.TagService
	i18nCatalog     *i18n.Catalog
}

func NewSubscriptionHandler(subscriptionService *service.SubscriptionService, settingsService *service.SettingsService, currencyService *service.CurrencyService, notifier *service.NotificationDispatcher, logoService *service.LogoService, categoryService *service.CategoryService, tagService *service.TagService, i18nCatalog *i18n.Catalog) *SubscriptionHandler {
	return &SubscriptionHandler{
		service:         subscriptionService,
		settingsService: settingsService,
		currencyService: currencyService,
		notifier:        notifier,
		logoService:     logoService,
		categoryService: categoryService,
		tagService:      tagService,
		i18nCatalog:     i18nCatalog,
	}
}

// sendHighCostAlert notifies every configured channel. Failures are logged
// and never fail the request.
func (h *SubscriptionHandler) sendHighCostAlert(sub *models.Subscription) {
	report := h.notifier.SendHighCostAlert(sub)
	if len(report.Failed) > 0 {
		log.Printf("Failed to send high-cost alert for subscription %d on some channels: %s", sub.ID, report.FailureSummary())
	}
}

func (h *SubscriptionHandler) getStats() (*models.Stats, error) {
	return h.service.GetStats(h.currencyService, h.settingsService.GetCurrency())
}

// activeLang resolves the user-preferred language code, defaulting to "en" when unset
// or when the requested language has no loaded translations.
func (h *SubscriptionHandler) activeLang() string {
	lang := h.settingsService.GetStringSettingWithDefault("lang", "en")
	if h.i18nCatalog != nil && !h.i18nCatalog.HasLanguage(lang) {
		return "en"
	}
	return lang
}

// enrichWithCurrencyConversion adds currency conversion info to subscriptions
func (h *SubscriptionHandler) enrichWithCurrencyConversion(subscriptions []models.Subscription) []SubscriptionWithConversion {
	displayCurrency := h.settingsService.GetCurrency()
	displaySymbol := h.settingsService.GetCurrencySymbol()

	result := make([]SubscriptionWithConversion, len(subscriptions))

	for i := range subscriptions {
		// Create a copy of the subscription for modification; this pattern is correct for Go 1.22+
		sub := subscriptions[i]
		enriched := SubscriptionWithConversion{
			Subscription:          &sub,
			DisplayCurrency:       displayCurrency,
			DisplayCurrencySymbol: displaySymbol,
			ShowConversion:        false,
		}

		if sub.OriginalCurrency != "" && sub.OriginalCurrency != displayCurrency {
			if conversion, err := h.currencyService.ConvertAmount(1, sub.OriginalCurrency, displayCurrency); err == nil {
				rate := conversion.Amount
				enriched.ConvertedCost = sub.Cost * rate
				enriched.ConvertedAnnualCost = sub.AnnualCost() * rate
				enriched.ConvertedMonthlyCost = sub.MonthlyCost() * rate
				enriched.ConvertedShareCost = sub.MyShareCost() * rate
				enriched.ShowConversion = true
				enriched.ConversionRateDate = conversion.RateDate
				enriched.ConversionRateStale = conversion.Stale
				// Attribute the rate to the source that produced it, which can
				// differ from the configured one until a refresh succeeds.
				enriched.RateSourceName = conversion.Source.Name
				enriched.RateSourceURL = conversion.Source.URL
			} else {
				// Without a usable rate, presenting the original amount avoids labeling
				// one currency's value with another currency's symbol.
				enriched.ConvertedCost = sub.Cost
				enriched.ConvertedAnnualCost = sub.AnnualCost()
				enriched.ConvertedMonthlyCost = sub.MonthlyCost()
				enriched.ConvertedShareCost = sub.MyShareCost()
				enriched.DisplayCurrency = sub.OriginalCurrency
				enriched.DisplayCurrencySymbol = service.CurrencySymbolForCode(sub.OriginalCurrency)
			}
		} else {
			// Same currency or no conversion needed
			enriched.ConvertedCost = sub.Cost
			enriched.ConvertedAnnualCost = sub.AnnualCost()
			enriched.ConvertedMonthlyCost = sub.MonthlyCost()
			enriched.ConvertedShareCost = sub.MyShareCost()
		}

		result[i] = enriched
	}

	return result
}

func sortSubscriptionsForDisplay(subscriptions []SubscriptionWithConversion, preferredCurrency string, rules []sortorder.Rule) {
	sort.SliceStable(subscriptions, func(i, j int) bool {
		left := subscriptions[i]
		right := subscriptions[j]
		for _, rule := range rules {
			comparison := 0
			switch rule.Field {
			case "name":
				comparison = cmp.Compare(left.Name, right.Name)
			case "category":
				comparison = cmp.Compare(left.Category.Name, right.Category.Name)
			case "cost":
				// Values in different currencies have no meaningful numerical order.
				// Keep the preferred currency first, then group remaining currencies.
				if left.DisplayCurrency != right.DisplayCurrency {
					if left.DisplayCurrency == preferredCurrency {
						return true
					}
					if right.DisplayCurrency == preferredCurrency {
						return false
					}
					return left.DisplayCurrency < right.DisplayCurrency
				}
				comparison = cmp.Compare(left.ConvertedCost, right.ConvertedCost)
			case "schedule":
				comparison = cmp.Compare(left.Schedule, right.Schedule)
			case "status":
				comparison = cmp.Compare(left.Status, right.Status)
			case "renewal_date":
				var leftDate, rightDate int64
				if left.RenewalDate != nil {
					leftDate = left.RenewalDate.UnixNano()
				}
				if right.RenewalDate != nil {
					rightDate = right.RenewalDate.UnixNano()
				}
				comparison = cmp.Compare(leftDate, rightDate)
			case "created_at":
				comparison = left.CreatedAt.Compare(right.CreatedAt)
			}
			if comparison != 0 {
				if rule.Direction == "desc" {
					return comparison > 0
				}
				return comparison < 0
			}
		}
		return false
	})
}

func (h *SubscriptionHandler) getSubscriptionsForDisplay(rules []sortorder.Rule) ([]SubscriptionWithConversion, error) {
	convertCost := false
	for _, rule := range rules {
		if rule.Field == "cost" {
			convertCost = true
			break
		}
	}
	// Preserve database ordering for other sort chains, including its default.
	if !convertCost {
		subscriptions, err := h.service.GetAllSorted(rules)
		if err != nil {
			return nil, err
		}
		return h.enrichWithCurrencyConversion(subscriptions), nil
	}
	subscriptions, err := h.service.GetAll()
	if err != nil {
		return nil, err
	}
	enriched := h.enrichWithCurrencyConversion(subscriptions)
	sortSubscriptionsForDisplay(enriched, h.settingsService.GetCurrency(), rules)
	return enriched, nil
}

// isHighCostWithCurrency checks if a subscription is high-cost, respecting currency conversion
// The threshold is in the user's display currency, so we convert the subscription's monthly cost
// to the display currency before comparing
func (h *SubscriptionHandler) isHighCostWithCurrency(subscription *models.Subscription) bool {
	threshold := h.settingsService.GetFloatSettingWithDefault("high_cost_threshold", 50.0)
	displayCurrency := h.settingsService.GetCurrency()

	// Get monthly cost in subscription's original currency
	monthlyCost := subscription.MonthlyCost()

	// Subscriptions without an original currency predate currency tracking and
	// retain the existing assumption that their cost uses the display currency.
	if subscription.OriginalCurrency == "" || subscription.OriginalCurrency == displayCurrency {
		return monthlyCost > threshold
	}

	// Convert monthly cost to display currency
	convertedMonthlyCost, err := h.currencyService.ConvertAmount(monthlyCost, subscription.OriginalCurrency, displayCurrency)
	if err != nil {
		// Comparing unlike currencies can produce a false alert, so defer the
		// classification until a conversion rate is available.
		log.Printf("Warning: Failed to convert currency for high-cost check (%s to %s): %v", subscription.OriginalCurrency, displayCurrency, err)
		return false
	}

	// Compare converted monthly cost against threshold
	return convertedMonthlyCost.Amount > threshold
}

// fetchAndSetLogo fetches a logo for a subscription if URL is provided and icon_url is empty
// This is a helper method to avoid code duplication between create and update handlers
func (h *SubscriptionHandler) fetchAndSetLogo(subscription *models.Subscription) {
	if subscription.URL == "" || subscription.IconURL != "" {
		return
	}

	iconURL, err := h.logoService.FetchLogoFromURL(subscription.URL)
	if err == nil && iconURL != "" {
		subscription.IconURL = iconURL
		log.Printf("Fetched logo: %s -> %s", subscription.URL, iconURL)
	} else if err != nil {
		log.Printf("Failed to fetch logo for URL %s: %v", subscription.URL, err)
	}
}

func parseScheduleInterval(s string) int {
	if s == "" {
		return 1
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 {
		return 1
	}
	return v
}

func parseShareCount(s string) int {
	if s == "" {
		return 1
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 {
		return 1
	}
	if v > 100 {
		// Cap at 100; nobody splits a subscription a hundred ways and unbounded ints
		// invite UI/math weirdness.
		return 100
	}
	return v
}

func parseCancellationNoticeDays(s string) int {
	if s == "" {
		return 0
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return models.ClampCancellationNoticeDays(v)
}

const invalidToCancelReminderDaysMessage = "To-cancel reminder days must be 3, 5, or 14."

// parseReferenceNumber trims a posted customer or contract number and reports
// an error message when it is longer than the model allows.
func parseReferenceNumber(label, val string) (string, string) {
	val = strings.TrimSpace(val)
	if utf8.RuneCountInString(val) > models.MaxReferenceNumberLength {
		return "", fmt.Sprintf("%s must be at most %d characters.", label, models.MaxReferenceNumberLength)
	}
	return val, ""
}

// parsePriceComponents reads the posted price components, a JSON list that may
// be empty to clear them, and returns an error message for the user when the
// list is not acceptable.
func parsePriceComponents(val string) (models.PriceComponents, string) {
	if strings.TrimSpace(val) == "" {
		return nil, ""
	}
	// Amount is a pointer so a component without one is refused, not stored as 0.
	var posted []struct {
		models.PriceComponent
		Amount *float64 `json:"amount"`
	}
	if err := json.Unmarshal([]byte(val), &posted); err != nil {
		return nil, "Price components must be a list of objects with label, amount, unit and optionally valid_from."
	}
	components := make(models.PriceComponents, len(posted))
	for i, p := range posted {
		if p.Amount == nil {
			return nil, fmt.Sprintf("Price component %d: amount is required.", i+1)
		}
		components[i] = p.PriceComponent
		components[i].Amount = *p.Amount
	}
	components, err := components.Normalize()
	if err != nil {
		msg := err.Error()
		return nil, strings.ToUpper(msg[:1]) + msg[1:] + "."
	}
	return components, ""
}

// truncateReferenceNumber trims a restored customer or contract number and cuts
// it to the length the form accepts.
func truncateReferenceNumber(val string) string {
	val = strings.TrimSpace(val)
	if runes := []rune(val); len(runes) > models.MaxReferenceNumberLength {
		val = string(runes[:models.MaxReferenceNumberLength])
	}
	return val
}

const (
	invalidMinimumTermEndMessage     = "Minimum term end must be a date (YYYY-MM-DD)."
	minimumTermEndBeforeStartMessage = "Minimum term end must be after the start date."
)

// parseMinimumTermEnd parses a posted minimum term end, which may be empty to
// clear it. Unlike the other dates, an unreadable value is rejected rather than
// cleared, because it changes the cancel-by deadline.
func parseMinimumTermEnd(val string) (*time.Time, string) {
	val = strings.TrimSpace(val)
	if val == "" {
		return nil, ""
	}
	d := parseDatePtr(val)
	if d == nil {
		return nil, invalidMinimumTermEndMessage
	}
	return d, ""
}

// sameDate reports whether two optional dates are both unset or the same instant.
func sameDate(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// validateMinimumTerm reports an error message when the minimum term would end
// on or before the subscription started.
func validateMinimumTerm(sub *models.Subscription) string {
	if sub.MinimumTermEnd != nil && sub.StartDate != nil && !sub.MinimumTermEnd.After(*sub.StartDate) {
		return minimumTermEndBeforeStartMessage
	}
	return ""
}

// parseToCancelReminderDays reads the posted lead time, reporting whether it is
// supported. Empty means the default.
func parseToCancelReminderDays(s string) (int, bool) {
	if s == "" {
		return models.DefaultToCancelReminderDays, true
	}
	v, err := strconv.Atoi(s)
	if err != nil || !models.ValidToCancelReminderDays(v) {
		return 0, false
	}
	return v, true
}

// Values the subscription form offers; the API accepts the same ones.
var (
	validSchedules = []string{"Monthly", "Annual", "Weekly", "Daily", "Quarterly"}
	validStatuses  = []string{"Active", "Cancelled", "Paused", "Trial"}
	validUsages    = []string{"High", "Medium", "Low", "None"}
)

// parseCost reads a posted cost. A cost may be zero (a free tier or trial)
// but not negative, and must be a finite number.
func parseCost(val string) (float64, string) {
	cost, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
	if err != nil || math.IsNaN(cost) || math.IsInf(cost, 0) {
		return 0, "Cost must be a number."
	}
	if cost < 0 {
		return 0, "Cost must not be negative."
	}
	return cost, ""
}

// canonicalChoice returns the allowed value that matches value ignoring case,
// so an API client sending "high" stores "High".
func canonicalChoice(value string, allowed []string) (string, bool) {
	for _, choice := range allowed {
		if strings.EqualFold(strings.TrimSpace(value), choice) {
			return choice, true
		}
	}
	return value, false
}

// validateSubscriptionInput checks, and spells as the form does, the fields a
// request set. checked reports whether a field was part of the request, so an
// update that leaves a field out is not refused over a value stored before
// validation existed.
func validateSubscriptionInput(sub *models.Subscription, checked func(field string) bool) string {
	var ok bool
	if checked("name") && strings.TrimSpace(sub.Name) == "" {
		return "Name is required."
	}
	if checked("schedule") {
		if sub.Schedule, ok = canonicalChoice(sub.Schedule, validSchedules); !ok {
			return "Schedule must be one of " + strings.Join(validSchedules, ", ") + "."
		}
	}
	if checked("status") {
		if sub.Status, ok = canonicalChoice(sub.Status, validStatuses); !ok {
			return "Status must be one of " + strings.Join(validStatuses, ", ") + "."
		}
	}
	if checked("usage") && strings.TrimSpace(sub.Usage) != "" {
		if sub.Usage, ok = canonicalChoice(sub.Usage, validUsages); !ok {
			return "Usage must be one of " + strings.Join(validUsages, ", ") + ", or empty."
		}
	}
	return ""
}

// respondSubscriptionFormError reports a rejected submission in the open form for
// HTMX requests and as JSON for API clients.
func respondSubscriptionFormError(c *gin.Context, message string) {
	if c.GetHeader("HX-Request") != "" {
		c.Header("HX-Retarget", "#form-errors")
		c.HTML(http.StatusBadRequest, "form-errors.html", gin.H{"Error": message})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": message})
}

func lastPostedBool(c *gin.Context, name string) (bool, bool) {
	values := c.PostFormArray(name)
	if len(values) == 0 {
		return false, false
	}
	return values[len(values)-1] == "true", true
}

func postedAutopay(c *gin.Context) (*bool, bool) {
	known, knownPosted := lastPostedBool(c, "autopay_known")
	if knownPosted && !known {
		return nil, false
	}

	value, posted := lastPostedBool(c, "autopay")
	if !posted {
		return nil, false
	}
	return &value, true
}

// parseDatePtr parses a date as "2006-01-02", or as the RFC 3339 timestamp the
// JSON API returns, so a subscription fetched from the API can be sent back
// unchanged. A timestamp keeps the calendar date it was written with and
// becomes midnight UTC, the same as the date-only form.
// Returns nil if the string is empty or if parsing fails.
// Logs parsing errors for debugging purposes.
func parseDatePtr(dateStr string) *time.Time {
	if dateStr == "" {
		return nil
	}
	if date, err := time.Parse("2006-01-02", dateStr); err == nil {
		return &date
	}
	if stamp, err := time.Parse(time.RFC3339Nano, dateStr); err == nil {
		date := time.Date(stamp.Year(), stamp.Month(), stamp.Day(), 0, 0, 0, 0, time.UTC)
		return &date
	}
	// Log parsing errors for debugging (invalid date format from form)
	log.Printf("Failed to parse date string '%s': expected format YYYY-MM-DD", dateStr)
	return nil
}

// Dashboard renders the main dashboard page
func (h *SubscriptionHandler) Dashboard(c *gin.Context) {
	stats, err := h.getStats()
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{"error": err.Error()})
		return
	}

	subscriptions, err := h.service.GetAll()
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{"error": err.Error()})
		return
	}

	// Enrich with currency conversion
	enrichedSubs := h.enrichWithCurrencyConversion(subscriptions)

	c.HTML(http.StatusOK, "dashboard.html", gin.H{
		"Title":          "Dashboard",
		"CurrentPage":    "dashboard",
		"Stats":          stats,
		"Subscriptions":  enrichedSubs,
		"Currency":       h.settingsService.GetCurrency(),
		"CurrencySymbol": h.settingsService.GetCurrencySymbol(),
		"DarkMode":       h.settingsService.IsDarkModeEnabled(),
		"Lang":           h.activeLang(),
	})
}

func subscriptionSortRules(c *gin.Context) []sortorder.Rule {
	if spec, exists := c.GetQuery("sorts"); exists {
		return sortorder.Parse(spec)
	}
	return sortorder.FromLegacy(c.Query("sort"), c.Query("order"))
}

// SubscriptionsList renders the subscriptions list page
func (h *SubscriptionHandler) SubscriptionsList(c *gin.Context) {
	rules := subscriptionSortRules(c)

	// Get sorted subscriptions
	enrichedSubs, err := h.getSubscriptionsForDisplay(rules)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{"error": err.Error()})
		return
	}

	c.HTML(http.StatusOK, "subscriptions.html", gin.H{
		"Title":          "Subscriptions",
		"CurrentPage":    "subscriptions",
		"Subscriptions":  enrichedSubs,
		"CurrencySymbol": h.settingsService.GetCurrencySymbol(),
		"DarkMode":       h.settingsService.IsDarkModeEnabled(),
		"SortSpec":       sortorder.Encode(rules),
		"GoDateFormat":   h.settingsService.GetGoDateFormat(),
		"Lang":           h.activeLang(),
	})
}

// Analytics renders the analytics page
func (h *SubscriptionHandler) Analytics(c *gin.Context) {
	stats, err := h.getStats()
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{"error": err.Error()})
		return
	}

	c.HTML(http.StatusOK, "analytics.html", gin.H{
		"Title":          "Analytics",
		"CurrentPage":    "analytics",
		"Stats":          stats,
		"Currency":       h.settingsService.GetCurrency(),
		"CurrencySymbol": h.settingsService.GetCurrencySymbol(),
		"DarkMode":       h.settingsService.IsDarkModeEnabled(),
		"Lang":           h.activeLang(),
	})
}

// Calendar renders the calendar page with subscription renewal dates
func (h *SubscriptionHandler) Calendar(c *gin.Context) {
	// Get all subscriptions with renewal dates
	subscriptions, err := h.service.GetAll()
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{"error": err.Error()})
		return
	}

	// Filter subscriptions with renewal dates and group by date
	// Create a simplified structure for JavaScript
	type Event struct {
		Name           string  `json:"name"`
		Cost           float64 `json:"cost"`
		CurrencySymbol string  `json:"currency_symbol"`
		Decimals       int     `json:"decimals"`
		ID             uint    `json:"id"`
		IconURL        string  `json:"icon_url"`
		Type           string  `json:"type"`
	}
	calendarSubscriptions := make([]models.Subscription, 0, len(subscriptions))
	for _, sub := range subscriptions {
		if sub.RenewalDate != nil && sub.Status == "Active" {
			calendarSubscriptions = append(calendarSubscriptions, sub)
		}
	}

	eventsByDate := make(map[string][]Event)
	for _, sub := range h.enrichWithCurrencyConversion(calendarSubscriptions) {
		event := Event{Name: sub.Name, Cost: sub.ConvertedCost, CurrencySymbol: sub.DisplayCurrencySymbol, Decimals: service.CurrencyDecimals(sub.DisplayCurrency), ID: sub.ID, IconURL: sub.IconURL, Type: "renewal"}
		dateKey := sub.RenewalDate.Format("2006-01-02")
		eventsByDate[dateKey] = append(eventsByDate[dateKey], event)
		if cancelBy := sub.CancelByDate(); cancelBy != nil {
			event.Type = "cancel_by"
			cancelKey := cancelBy.Format("2006-01-02")
			eventsByDate[cancelKey] = append(eventsByDate[cancelKey], event)
		}
	}

	// Get current month/year or from query params
	now := time.Now()
	year := now.Year()
	month := int(now.Month())

	if y := c.Query("year"); y != "" {
		if yInt, err := strconv.Atoi(y); err == nil {
			year = yInt
		}
	}
	if m := c.Query("month"); m != "" {
		if mInt, err := strconv.Atoi(m); err == nil {
			month = mInt
		}
	}

	// Validate month range
	if month < 1 {
		month = 1
	}
	if month > 12 {
		month = 12
	}

	// Calculate previous and next month
	firstOfMonth := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	prevMonth := firstOfMonth.AddDate(0, -1, 0)
	nextMonth := firstOfMonth.AddDate(0, 1, 0)

	// Serialize events to JSON for JavaScript
	eventsJSON, _ := json.Marshal(eventsByDate)

	// Prevent caching to ensure calendar updates when navigating months
	c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")

	// Build iCal subscription URL if enabled
	icalSubscriptionEnabled := h.settingsService.IsICalSubscriptionEnabled()
	var icalSubscriptionURL string
	if icalSubscriptionEnabled {
		token, err := h.settingsService.GetOrGenerateICalToken()
		if err == nil {
			icalSubscriptionURL = buildBaseURL(c, h.settingsService.GetBaseURL()) + "/ical/" + token
		}
	}

	lang := h.activeLang()
	monthKey := fmt.Sprintf("month.%d", int(firstOfMonth.Month()))
	monthName := h.i18nCatalog.T(lang, monthKey)
	if monthName == monthKey {
		monthName = firstOfMonth.Format("January")
	}

	c.HTML(http.StatusOK, "calendar.html", gin.H{
		"Title":                   "Calendar",
		"CurrentPage":             "calendar",
		"Year":                    year,
		"Month":                   month,
		"MonthName":               fmt.Sprintf("%s %d", monthName, firstOfMonth.Year()),
		"EventsByDate":            template.JS(string(eventsJSON)),
		"FirstOfMonth":            firstOfMonth,
		"PrevMonth":               prevMonth,
		"NextMonth":               nextMonth,
		"DarkMode":                h.settingsService.IsDarkModeEnabled(),
		"ICalSubscriptionEnabled": icalSubscriptionEnabled,
		"ICalSubscriptionURL":     icalSubscriptionURL,
		"Lang":                    lang,
	})
}

// generateICalContent generates iCal content for all active subscriptions
// If forSubscription is true, adds subscription-friendly properties for calendar polling
func (h *SubscriptionHandler) generateICalContent(forSubscription bool) (string, error) {
	subscriptions, err := h.service.GetAll()
	if err != nil {
		return "", err
	}

	icalContent := "BEGIN:VCALENDAR\r\n"
	icalContent += "VERSION:2.0\r\n"
	icalContent += "PRODID:-//SubTrackr//Subscription Renewals//EN\r\n"
	icalContent += "CALSCALE:GREGORIAN\r\n"
	icalContent += "METHOD:PUBLISH\r\n"

	if forSubscription {
		icalContent += "X-WR-CALNAME:SubTrackr Renewals\r\n"
		icalContent += "REFRESH-INTERVAL;VALUE=DURATION:PT1H\r\n"
		icalContent += "X-PUBLISHED-TTL:PT1H\r\n"
	}

	now := time.Now()
	for _, sub := range subscriptions {
		if sub.RenewalDate != nil && sub.Status == "Active" {
			// Renewals have no time of day: an all-day event shows on the same date
			// in every time zone, where a 00:00Z event moves a day back west of UTC
			dtStart := sub.RenewalDate.UTC().Format("20060102")
			dtEnd := sub.RenewalDate.UTC().AddDate(0, 0, 1).Format("20060102")
			dtStamp := now.Format("20060102T150000Z")
			uid := fmt.Sprintf("subtrackr-%d-%d@subtrackr", sub.ID, sub.RenewalDate.Unix())

			summary := fmt.Sprintf("%s Renewal", sub.Name)
			subCurrency := h.settingsService.GetCurrency()
			subCurrencySymbol := h.settingsService.GetCurrencySymbol()
			if sub.OriginalCurrency != "" && sub.OriginalCurrency != subCurrency {
				subCurrency = sub.OriginalCurrency
				subCurrencySymbol = service.CurrencySymbolForCode(sub.OriginalCurrency)
			}
			description := fmt.Sprintf("Subscription: %s\nCost: %s%s\nSchedule: %s", sub.Name, subCurrencySymbol, service.FormatAmount(sub.Cost, subCurrency), sub.DisplaySchedule())
			if sub.URL != "" {
				description += fmt.Sprintf("\nURL: %s", sub.URL)
			}

			icalContent += "BEGIN:VEVENT\r\n"
			icalContent += fmt.Sprintf("UID:%s\r\n", uid)
			icalContent += fmt.Sprintf("DTSTAMP:%s\r\n", dtStamp)
			icalContent += fmt.Sprintf("DTSTART;VALUE=DATE:%s\r\n", dtStart)
			icalContent += fmt.Sprintf("DTEND;VALUE=DATE:%s\r\n", dtEnd)
			icalContent += fmt.Sprintf("SUMMARY:%s\r\n", escapeICalText(summary))
			icalContent += fmt.Sprintf("DESCRIPTION:%s\r\n", escapeICalText(description))
			icalContent += "STATUS:CONFIRMED\r\n"
			icalContent += "SEQUENCE:0\r\n"

			interval := sub.ScheduleInterval
			if interval < 1 {
				interval = 1
			}
			switch sub.Schedule {
			case "Daily":
				icalContent += fmt.Sprintf("RRULE:FREQ=DAILY;INTERVAL=%d\r\n", interval)
			case "Weekly":
				icalContent += fmt.Sprintf("RRULE:FREQ=WEEKLY;INTERVAL=%d\r\n", interval)
			case "Monthly":
				icalContent += fmt.Sprintf("RRULE:FREQ=MONTHLY;INTERVAL=%d\r\n", interval)
			case "Quarterly":
				icalContent += fmt.Sprintf("RRULE:FREQ=MONTHLY;INTERVAL=%d\r\n", 3*interval)
			case "Annual":
				icalContent += fmt.Sprintf("RRULE:FREQ=YEARLY;INTERVAL=%d\r\n", interval)
			}

			icalContent += "END:VEVENT\r\n"

			// Companion event for the cancellation deadline, so external calendars
			// show the last day to cancel and not just the renewal itself. No RRULE:
			// the deadline is derived from the current renewal date each refresh.
			if cancelBy := sub.CancelByDate(); cancelBy != nil {
				cancelStart := cancelBy.UTC().Format("20060102")
				cancelEnd := cancelBy.UTC().AddDate(0, 0, 1).Format("20060102")
				cancelUID := fmt.Sprintf("subtrackr-cancelby-%d-%d@subtrackr", sub.ID, cancelBy.Unix())

				icalContent += "BEGIN:VEVENT\r\n"
				icalContent += fmt.Sprintf("UID:%s\r\n", cancelUID)
				icalContent += fmt.Sprintf("DTSTAMP:%s\r\n", dtStamp)
				icalContent += fmt.Sprintf("DTSTART;VALUE=DATE:%s\r\n", cancelStart)
				icalContent += fmt.Sprintf("DTEND;VALUE=DATE:%s\r\n", cancelEnd)
				var cancelDescription string
				if sub.CancelsAtTermEnd() {
					cancelDescription = fmt.Sprintf("Last day to cancel %s before its minimum term ends on %s (%d days notice required).",
						sub.Name, sub.CancellationEffectiveDate().Format("2006-01-02"), sub.CancellationNoticeDays)
				} else {
					cancelDescription = fmt.Sprintf("Last day to cancel %s before it renews on %s (%d days notice required).",
						sub.Name, sub.RenewalDate.Format("2006-01-02"), sub.CancellationNoticeDays)
				}
				if sub.URL != "" {
					cancelDescription += fmt.Sprintf("\nURL: %s", sub.URL)
				}
				icalContent += fmt.Sprintf("SUMMARY:%s\r\n", escapeICalText("Cancel "+sub.Name+" by today"))
				icalContent += fmt.Sprintf("DESCRIPTION:%s\r\n", escapeICalText(cancelDescription))
				icalContent += "STATUS:CONFIRMED\r\n"
				icalContent += "SEQUENCE:0\r\n"
				icalContent += "END:VEVENT\r\n"
			}
		}
	}

	icalContent += "END:VCALENDAR\r\n"
	return icalContent, nil
}

// ExportICal generates and downloads an iCal file with all subscription renewal dates
func (h *SubscriptionHandler) ExportICal(c *gin.Context) {
	icalContent, err := h.generateICalContent(false)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.Header("Content-Type", "text/calendar; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="subtrackr-renewals.ics"`)
	c.Data(http.StatusOK, "text/calendar; charset=utf-8", []byte(icalContent))
}

// ServeICalSubscription serves iCal content for calendar subscription (public, token-validated)
func (h *SubscriptionHandler) ServeICalSubscription(c *gin.Context) {
	token := c.Param("token")

	if !h.settingsService.IsICalSubscriptionEnabled() {
		c.String(http.StatusNotFound, "iCal subscription is not enabled")
		return
	}

	if !h.settingsService.ValidateICalToken(token) {
		c.String(http.StatusUnauthorized, "Invalid token")
		return
	}

	icalContent, err := h.generateICalContent(true)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to generate calendar")
		return
	}

	c.Header("Content-Type", "text/calendar; charset=utf-8")
	c.Data(http.StatusOK, "text/calendar; charset=utf-8", []byte(icalContent))
}

// Settings renders the settings page
func (h *SubscriptionHandler) Settings(c *gin.Context) {
	// Load SMTP config if available (without password)
	var smtpConfig *models.SMTPConfig
	smtpConfigured := false
	config, err := h.settingsService.GetSMTPConfig()
	if err == nil && config != nil {
		// Don't include password in template
		config.Password = ""
		smtpConfig = config
		smtpConfigured = true
	}

	// Load Pushover config if available
	var pushoverConfig *models.PushoverConfig
	pushoverConfigured := false
	pushoverCfg, err := h.settingsService.GetPushoverConfig()
	if err == nil && pushoverCfg != nil {
		pushoverConfig = pushoverCfg
		pushoverConfigured = true
	}

	// Load Webhook config if available
	var webhookConfig *models.WebhookConfig
	webhookConfigured := false
	webhookCfg, err := h.settingsService.GetWebhookConfig()
	if err == nil && webhookCfg != nil && webhookCfg.URL != "" {
		webhookConfig = webhookCfg
		webhookConfigured = true
	}

	// Load Telegram config if available
	var telegramConfig *models.TelegramConfig
	telegramConfigured := false
	telegramCfg, err := h.settingsService.GetTelegramConfig()
	if err == nil && telegramCfg != nil && telegramCfg.BotToken != "" {
		telegramConfig = telegramCfg
		telegramConfigured = true
	}

	ntfyConfig, ntfyConfigured := ntfySettingsView(h.settingsService)
	gotifyConfig, gotifyConfigured := gotifySettingsView(h.settingsService)

	// Get auth settings
	authEnabled := h.settingsService.IsAuthEnabled()
	authUsername, _ := h.settingsService.GetAuthUsername()
	var oidcConfig *models.OIDCConfig
	oidcConfigured := false
	oidcCfg, err := h.settingsService.GetOIDCConfig()
	if err == nil && oidcCfg != nil {
		oidcConfigured = oidcCfg.IssuerURL != "" && oidcCfg.ClientID != "" && oidcCfg.ClientSecret != ""
		oidcCfg.ClientSecret = ""
		oidcConfig = oidcCfg
	}

	// Build iCal subscription URL if enabled
	icalSubscriptionEnabled := h.settingsService.IsICalSubscriptionEnabled()
	var icalSubscriptionURL string
	if icalSubscriptionEnabled {
		token, err := h.settingsService.GetOrGenerateICalToken()
		if err == nil {
			icalSubscriptionURL = buildBaseURL(c, h.settingsService.GetBaseURL()) + "/ical/" + token
		}
	}

	var conversionEnabled, sourceMisconfigured bool
	var rateSource service.RateSource
	if h.currencyService != nil {
		conversionEnabled = h.currencyService.IsEnabled()
		sourceMisconfigured = h.currencyService.SourceMisconfigured()
		rateSource = h.currencyService.RateSource()
	}

	c.HTML(http.StatusOK, "settings.html", gin.H{
		"Title":                        "Settings",
		"CurrencyConversionEnabled":    conversionEnabled,
		"CurrencySourceMisconfigured":  sourceMisconfigured,
		"RateSource":                   rateSource,
		"CurrentPage":                  "settings",
		"Currency":                     h.settingsService.GetCurrency(),
		"CurrencySymbol":               h.settingsService.GetCurrencySymbol(),
		"RenewalReminders":             h.settingsService.GetBoolSettingWithDefault("renewal_reminders", false),
		"HighCostAlerts":               h.settingsService.GetBoolSettingWithDefault("high_cost_alerts", true),
		"PushoverConfig":               pushoverConfig,
		"PushoverConfigured":           pushoverConfigured,
		"HighCostThreshold":            h.settingsService.GetFloatSettingWithDefault("high_cost_threshold", 50.0),
		"ReminderDays":                 h.settingsService.GetIntSettingWithDefault("reminder_days", 7),
		"ReminderDaysList":             h.settingsService.GetStringSettingWithDefault("reminder_days_list", ""),
		"CancellationReminders":        h.settingsService.GetBoolSettingWithDefault("cancellation_reminders", false),
		"CancellationReminderDays":     h.settingsService.GetIntSettingWithDefault("cancellation_reminder_days", 7),
		"CancellationReminderDaysList": h.settingsService.GetStringSettingWithDefault("cancellation_reminder_days_list", ""),
		"DarkMode":                     h.settingsService.IsDarkModeEnabled(),
		"Version":                      version.GetVersion(),
		"SMTPConfig":                   smtpConfig,
		"SMTPConfigured":               smtpConfigured,
		"AuthEnabled":                  authEnabled,
		"AuthUsername":                 authUsername,
		"AuthWarningEnabled":           h.settingsService.IsAuthWarningEnabled(),
		"LoginOff":                     !h.settingsService.IsAnyAuthEnabled(),
		"OIDCConfig":                   oidcConfig,
		"OIDCConfigured":               oidcConfigured,
		"ICalSubscriptionEnabled":      icalSubscriptionEnabled,
		"ICalSubscriptionURL":          icalSubscriptionURL,
		"BaseURL":                      h.settingsService.GetBaseURL(),
		"Currencies":                   service.GetAvailableCurrencies(),
		"DateFormat":                   h.settingsService.GetDateFormat(),
		"WebhookConfig":                webhookConfig,
		"WebhookConfigured":            webhookConfigured,
		"TelegramConfig":               telegramConfig,
		"TelegramConfigured":           telegramConfigured,
		"NtfyConfig":                   ntfyConfig,
		"NtfyConfigured":               ntfyConfigured,
		"GotifyConfig":                 gotifyConfig,
		"GotifyConfigured":             gotifyConfigured,
		"Lang":                         h.activeLang(),
		"Languages":                    h.i18nCatalog.AvailableLanguages(),
	})
}

// API endpoints for HTMX

// GetSubscriptions returns subscriptions as HTML fragments
func (h *SubscriptionHandler) GetSubscriptions(c *gin.Context) {
	rules := subscriptionSortRules(c)

	// Get sorted subscriptions
	enrichedSubs, err := h.getSubscriptionsForDisplay(rules)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.HTML(http.StatusOK, "subscription-list.html", gin.H{
		"Subscriptions":  enrichedSubs,
		"CurrencySymbol": h.settingsService.GetCurrencySymbol(),
		"SortSpec":       sortorder.Encode(rules),
		"GoDateFormat":   h.settingsService.GetGoDateFormat(),
		"Lang":           h.activeLang(),
	})
}

// GetSubscriptionsAPI returns subscriptions as JSON for API calls
func (h *SubscriptionHandler) GetSubscriptionsAPI(c *gin.Context) {
	subscriptions, err := h.service.GetAll()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, subscriptions)
}

// CreateSubscription handles creating a new subscription
func (h *SubscriptionHandler) CreateSubscription(c *gin.Context) {
	var subscription models.Subscription

	// Parse form data
	subscription.Name = c.PostForm("name")
	subscription.Label = c.PostForm("label")
	// Parse category_id as uint
	if categoryIDStr := c.PostForm("category_id"); categoryIDStr != "" {
		if categoryID, err := strconv.ParseUint(categoryIDStr, 10, 32); err == nil {
			subscription.CategoryID = uint(categoryID)
		}
	}
	// Like the form, a request that leaves these out gets the form's defaults.
	subscription.Schedule = c.PostForm("schedule")
	if subscription.Schedule == "" {
		subscription.Schedule = "Monthly"
	}
	subscription.ScheduleInterval = parseScheduleInterval(c.PostForm("schedule_interval"))
	subscription.ShareCount = parseShareCount(c.PostForm("share_count"))
	subscription.Status = c.PostForm("status")
	if subscription.Status == "" {
		subscription.Status = "Active"
	}
	subscription.OriginalCurrency = c.PostForm("original_currency")
	if subscription.OriginalCurrency == "" {
		subscription.OriginalCurrency = h.settingsService.GetCurrency()
	}
	subscription.PaymentMethod = c.PostForm("payment_method")
	subscription.Account = c.PostForm("account")
	var msg string
	if subscription.CustomerNumber, msg = parseReferenceNumber("Customer number", c.PostForm("customer_number")); msg != "" {
		respondSubscriptionFormError(c, msg)
		return
	}
	if subscription.ContractNumber, msg = parseReferenceNumber("Contract number", c.PostForm("contract_number")); msg != "" {
		respondSubscriptionFormError(c, msg)
		return
	}
	if subscription.PriceComponents, msg = parsePriceComponents(c.PostForm("price_components")); msg != "" {
		respondSubscriptionFormError(c, msg)
		return
	}
	subscription.URL = c.PostForm("url")
	subscription.IconURL = c.PostForm("icon_url")
	subscription.Notes = c.PostForm("notes")
	subscription.Usage = c.PostForm("usage")

	// Default reminders to enabled unless explicitly set to false.
	if reminderEnabled, posted := lastPostedBool(c, "reminder_enabled"); posted {
		subscription.ReminderEnabled = reminderEnabled
	} else {
		subscription.ReminderEnabled = true
	}
	if autopay, posted := postedAutopay(c); posted {
		subscription.Autopay = autopay
	}

	// Parse cost
	if costStr := c.PostForm("cost"); costStr != "" {
		if subscription.Cost, msg = parseCost(costStr); msg != "" {
			respondSubscriptionFormError(c, msg)
			return
		}
	}

	// Parse dates using helper function
	subscription.StartDate = parseDatePtr(c.PostForm("start_date"))
	subscription.RenewalDate = parseDatePtr(c.PostForm("renewal_date"))
	subscription.CancellationDate = parseDatePtr(c.PostForm("cancellation_date"))
	subscription.CancellationNoticeDays = parseCancellationNoticeDays(c.PostForm("cancellation_notice_days"))
	if subscription.MinimumTermEnd, msg = parseMinimumTermEnd(c.PostForm("minimum_term_end")); msg != "" {
		respondSubscriptionFormError(c, msg)
		return
	}
	if msg = validateMinimumTerm(&subscription); msg != "" {
		respondSubscriptionFormError(c, msg)
		return
	}

	if toCancel, posted := lastPostedBool(c, "to_cancel"); posted {
		subscription.ToCancel = toCancel
	}
	reminderDays, valid := parseToCancelReminderDays(c.PostForm("to_cancel_reminder_days"))
	if !valid {
		respondSubscriptionFormError(c, invalidToCancelReminderDaysMessage)
		return
	}
	subscription.ToCancelReminderDays = reminderDays
	if msg = validateSubscriptionInput(&subscription, func(string) bool { return true }); msg != "" {
		respondSubscriptionFormError(c, msg)
		return
	}

	// Fetch logo synchronously before creation if URL is provided and icon_url is empty
	h.fetchAndSetLogo(&subscription)

	// Create subscription
	created, err := h.service.Create(&subscription)
	if err != nil {
		// Log the error for debugging
		log.Printf("Failed to create subscription: %v", err)
		log.Printf("Subscription data: Name=%s, CategoryID=%d, Status=%s, Schedule=%s",
			subscription.Name, subscription.CategoryID, subscription.Status, subscription.Schedule)

		if c.GetHeader("HX-Request") != "" {
			c.Header("HX-Retarget", "#form-errors")
			c.HTML(http.StatusBadRequest, "form-errors.html", gin.H{
				"Error": "Unable to create subscription. Check the selected category and try again.",
			})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Unable to create subscription. Check the selected category and try again."})
		}
		return
	}

	// Apply tags if provided
	if tagsInput, ok := c.GetPostForm("tags"); ok {
		if _, err := h.tagService.SetSubscriptionTags(created.ID, service.ParseTagsInput(tagsInput)); err != nil {
			log.Printf("Warning: Failed to set tags on new subscription %d: %v", created.ID, err)
		}
	}

	// Send high-cost alerts through every configured channel if applicable
	if h.isHighCostWithCurrency(created) {
		// Reload subscription with category for email template
		subscriptionWithCategory, err := h.service.GetByID(created.ID)
		if err == nil && subscriptionWithCategory != nil {
			h.sendHighCostAlert(subscriptionWithCategory)
		}
	}

	if c.GetHeader("HX-Request") != "" {
		c.Header("HX-Refresh", "true")
		c.Status(http.StatusCreated)
	} else {
		c.JSON(http.StatusCreated, created)
	}
}

// DuplicateSubscription creates a copy of an existing subscription with " (Copy)" appended to the name.
func (h *SubscriptionHandler) DuplicateSubscription(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}

	created, tagNames, err := h.service.Duplicate(uint(id))
	if err != nil {
		log.Printf("Failed to duplicate subscription %d: %v", id, err)
		// Duplicate is a list action, so there may be no open form to retarget.
		// The shared HTMX error handler presents this message without replacing
		// the list or the button that initiated the request.
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to duplicate subscription. Please try again."})
		return
	}

	if len(tagNames) > 0 {
		if _, err := h.tagService.SetSubscriptionTags(created.ID, tagNames); err != nil {
			log.Printf("Warning: Failed to copy tags onto duplicate of subscription %d: %v", id, err)
		}
	}

	if c.GetHeader("HX-Request") != "" {
		c.Header("HX-Refresh", "true")
		c.Status(http.StatusCreated)
	} else {
		c.JSON(http.StatusCreated, created)
	}
}

// GetSubscription returns a single subscription
func (h *SubscriptionHandler) GetSubscription(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}

	subscription, err := h.service.GetByID(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Subscription not found"})
		return
	}

	c.JSON(http.StatusOK, subscription)
}

// UpdateSubscription handles updating an existing subscription
func (h *SubscriptionHandler) UpdateSubscription(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}

	// Fetch existing subscription first — only overwrite fields actually sent in the request
	existing, err := h.service.GetByID(uint(id))
	if err != nil || existing == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Subscription not found"})
		return
	}

	wasHighCost := h.isHighCostWithCurrency(existing)

	termBefore, startBefore := existing.MinimumTermEnd, existing.StartDate
	// The edit form posts every field back. A schedule, status or usage stored
	// before validation existed is only checked once the request changes it.
	storedChoices := map[string]string{"schedule": existing.Schedule, "status": existing.Status, "usage": existing.Usage}

	// Merge form data: only update fields that were actually submitted
	if val, ok := c.GetPostForm("name"); ok {
		existing.Name = val
	}
	if val, ok := c.GetPostForm("label"); ok {
		existing.Label = val
	}
	if val, ok := c.GetPostForm("category_id"); ok && val != "" {
		if categoryID, err := strconv.ParseUint(val, 10, 32); err == nil {
			existing.CategoryID = uint(categoryID)
		}
	}
	if val, ok := c.GetPostForm("schedule"); ok {
		existing.Schedule = val
	}
	if val, ok := c.GetPostForm("schedule_interval"); ok {
		existing.ScheduleInterval = parseScheduleInterval(val)
	}
	if val, ok := c.GetPostForm("share_count"); ok {
		existing.ShareCount = parseShareCount(val)
	}
	if val, ok := c.GetPostForm("status"); ok {
		existing.Status = val
	}
	if val, ok := c.GetPostForm("original_currency"); ok {
		if val == "" {
			existing.OriginalCurrency = h.settingsService.GetCurrency()
		} else {
			existing.OriginalCurrency = val
		}
	}
	if val, ok := c.GetPostForm("payment_method"); ok {
		existing.PaymentMethod = val
	}
	if val, ok := c.GetPostForm("account"); ok {
		existing.Account = val
	}
	if val, ok := c.GetPostForm("customer_number"); ok {
		parsed, msg := parseReferenceNumber("Customer number", val)
		if msg != "" {
			respondSubscriptionFormError(c, msg)
			return
		}
		existing.CustomerNumber = parsed
	}
	if val, ok := c.GetPostForm("contract_number"); ok {
		parsed, msg := parseReferenceNumber("Contract number", val)
		if msg != "" {
			respondSubscriptionFormError(c, msg)
			return
		}
		existing.ContractNumber = parsed
	}
	if val, ok := c.GetPostForm("price_components"); ok {
		parsed, msg := parsePriceComponents(val)
		if msg != "" {
			respondSubscriptionFormError(c, msg)
			return
		}
		existing.PriceComponents = parsed
	}

	// Track URL changes for logo refresh
	oldURL := existing.URL
	if val, ok := c.GetPostForm("url"); ok {
		existing.URL = val
	}
	urlChanged := existing.URL != oldURL

	if val, ok := c.GetPostForm("icon_url"); ok && val != "" {
		existing.IconURL = val
	} else if urlChanged {
		// URL changed but no explicit icon — re-fetch
		existing.IconURL = ""
	}

	if val, ok := c.GetPostForm("notes"); ok {
		existing.Notes = val
	}
	if val, ok := c.GetPostForm("usage"); ok {
		existing.Usage = val
	}
	if reminderEnabled, posted := lastPostedBool(c, "reminder_enabled"); posted {
		existing.ReminderEnabled = reminderEnabled
	}
	if autopay, posted := postedAutopay(c); posted {
		existing.Autopay = autopay
	}
	if val, ok := c.GetPostForm("cost"); ok && val != "" {
		cost, msg := parseCost(val)
		if msg != "" {
			respondSubscriptionFormError(c, msg)
			return
		}
		existing.Cost = cost
	}
	if msg := validateSubscriptionInput(existing, func(field string) bool {
		val, posted := c.GetPostForm(field)
		if stored, isChoice := storedChoices[field]; isChoice {
			return posted && val != stored
		}
		return posted
	}); msg != "" {
		respondSubscriptionFormError(c, msg)
		return
	}

	// Parse dates — only update if the field was submitted
	if val, ok := c.GetPostForm("start_date"); ok {
		existing.StartDate = parseDatePtr(val)
	}
	if val, ok := c.GetPostForm("renewal_date"); ok {
		existing.RenewalDate = parseDatePtr(val)
	}
	if val, ok := c.GetPostForm("cancellation_date"); ok {
		existing.CancellationDate = parseDatePtr(val)
	}
	if val, ok := c.GetPostForm("cancellation_notice_days"); ok {
		if parsed := parseCancellationNoticeDays(val); parsed != existing.CancellationNoticeDays {
			existing.CancellationNoticeDays = parsed
			// The reminder anchor moved: clear renewal-reminder dedup state so the
			// windows for the new anchor can fire this cycle.
			existing.LastReminderSent = nil
			existing.LastReminderRenewalDate = nil
			existing.LastReminderWindow = -1
		}
	}
	if val, ok := c.GetPostForm("minimum_term_end"); ok {
		parsed, msg := parseMinimumTermEnd(val)
		if msg != "" {
			respondSubscriptionFormError(c, msg)
			return
		}
		existing.MinimumTermEnd = parsed
	}
	// Only a change to either date is checked: the edit form always posts both,
	// and a restored subscription with an odd term must stay editable otherwise.
	if !sameDate(termBefore, existing.MinimumTermEnd) || !sameDate(startBefore, existing.StartDate) {
		if msg := validateMinimumTerm(existing); msg != "" {
			respondSubscriptionFormError(c, msg)
			return
		}
	}
	if toCancel, posted := lastPostedBool(c, "to_cancel"); posted {
		existing.ToCancel = toCancel
	}
	if val := c.PostForm("to_cancel_reminder_days"); val != "" {
		reminderDays, valid := parseToCancelReminderDays(val)
		if !valid {
			respondSubscriptionFormError(c, invalidToCancelReminderDaysMessage)
			return
		}
		existing.ToCancelReminderDays = reminderDays
	}

	// Fetch new logo if URL changed or URL is set but no icon
	if urlChanged || (existing.URL != "" && existing.IconURL == "") {
		h.fetchAndSetLogo(existing)
	}

	// Update subscription
	updated, err := h.service.Update(uint(id), existing)
	if err != nil {
		log.Printf("Failed to update subscription %d: %v", id, err)
		c.Header("HX-Retarget", "#form-errors")
		c.HTML(http.StatusBadRequest, "form-errors.html", gin.H{
			"Error": "Unable to update subscription. Check the selected category and try again.",
		})
		return
	}

	// Apply tags if the field was submitted (allow clearing by submitting empty string)
	if tagsInput, ok := c.GetPostForm("tags"); ok {
		if _, err := h.tagService.SetSubscriptionTags(uint(id), service.ParseTagsInput(tagsInput)); err != nil {
			log.Printf("Warning: Failed to set tags on subscription %d: %v", id, err)
		}
	}

	// Send high-cost alerts if subscription became high-cost (wasn't before, but is now)
	if updated != nil && !wasHighCost && h.isHighCostWithCurrency(updated) {
		// Reload subscription with category for email template
		subscriptionWithCategory, err := h.service.GetByID(updated.ID)
		if err == nil && subscriptionWithCategory != nil {
			h.sendHighCostAlert(subscriptionWithCategory)
		}
	}

	// Return success response that triggers a page refresh
	c.Header("HX-Refresh", "true")
	c.Status(http.StatusOK)
}

// DeleteSubscription handles deleting a subscription
func (h *SubscriptionHandler) DeleteSubscription(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}

	err = h.service.Delete(uint(id))
	if err != nil {
		log.Printf("Failed to delete subscription %d: %v", id, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Unable to delete subscription. Please try again."})
		return
	}

	// Return success response that triggers a page refresh
	c.Header("HX-Refresh", "true")
	c.Status(http.StatusOK)
}

// GetStats returns current statistics
func (h *SubscriptionHandler) GetStats(c *gin.Context) {
	stats, err := h.getStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, stats)
}

func subscriptionFormCurrency(subscription *models.Subscription, preferredCurrency string) string {
	if subscription != nil && subscription.OriginalCurrency != "" {
		return subscription.OriginalCurrency
	}
	return preferredCurrency
}

// GetSubscriptionForm returns the subscription form (for add/edit)
func (h *SubscriptionHandler) GetSubscriptionForm(c *gin.Context) {
	var subscription *models.Subscription
	isEdit := false

	// Check if this is an edit form
	if idStr := c.Param("id"); idStr != "" {
		id, err := strconv.ParseUint(idStr, 10, 32)
		if err == nil {
			sub, err := h.service.GetByID(uint(id))
			if err == nil {
				subscription = sub
				isEdit = true
			}
		}
	}

	categories, err := h.service.GetAllCategories()
	if err != nil {
		categories = []models.Category{}
	}

	// Build comma-separated tag names for the edit form
	tagsCSV := ""
	if subscription != nil && len(subscription.Tags) > 0 {
		names := make([]string, len(subscription.Tags))
		for i, t := range subscription.Tags {
			names[i] = t.Name
		}
		tagsCSV = strings.Join(names, ", ")
	}
	formCurrency := subscriptionFormCurrency(subscription, h.settingsService.GetCurrency())
	availableCurrencies := service.GetAvailableCurrencies()
	extraCurrency := true
	for _, currency := range availableCurrencies {
		if currency.Code == formCurrency {
			extraCurrency = false
			break
		}
	}

	c.HTML(http.StatusOK, "subscription-form.html", gin.H{
		"GoDateFormat":   h.settingsService.GetGoDateFormat(),
		"Subscription":   subscription,
		"IsEdit":         isEdit,
		"CurrencySymbol": service.CurrencySymbolForCode(formCurrency),
		"FormCurrency":   formCurrency,
		"Categories":     categories,
		"Currencies":     availableCurrencies,
		"ExtraCurrency":  extraCurrency,
		"TagsCSV":        tagsCSV,
		"Lang":           h.activeLang(),
	})
}

// PreviewToCancel renders the form's cancel-by explanation for the values
// currently in the form, so it follows edits before they are saved. It reads
// the form only and stores nothing.
func (h *SubscriptionHandler) PreviewToCancel(c *gin.Context) {
	sub := models.Subscription{
		Status:                 c.PostForm("status"),
		Schedule:               c.PostForm("schedule"),
		ScheduleInterval:       parseScheduleInterval(c.PostForm("schedule_interval")),
		StartDate:              parseDatePtr(c.PostForm("start_date")),
		RenewalDate:            parseDatePtr(c.PostForm("renewal_date")),
		CancellationNoticeDays: models.ClampCancellationNoticeDays(parseCancellationNoticeDays(c.PostForm("cancellation_notice_days"))),
	}
	if canonical, ok := canonicalChoice(sub.Status, validStatuses); ok {
		sub.Status = canonical
	}
	// An edit keeps the stored date calculation, which can differ near month end.
	if id, err := strconv.ParseUint(c.PostForm("subscription_id"), 10, 32); err == nil {
		if stored, err := h.service.GetByID(uint(id)); err == nil && stored != nil {
			sub.DateCalculationVersion = stored.DateCalculationVersion
		}
	}
	// An invalid term end is reported when the form is saved; here it is left out.
	sub.MinimumTermEnd, _ = parseMinimumTermEnd(c.PostForm("minimum_term_end"))
	sub.ToCancel, _ = lastPostedBool(c, "to_cancel")
	sub.NormalizeToCancel()
	sub.FillRenewalDateForPreview(time.Now())

	c.HTML(http.StatusOK, "to-cancel-preview", gin.H{
		"GoDateFormat": h.settingsService.GetGoDateFormat(),
		"Subscription": &sub,
		"Lang":         h.activeLang(),
	})
}

// ExportCSV exports all subscriptions as CSV
func (h *SubscriptionHandler) ExportCSV(c *gin.Context) {
	subscriptions, err := h.service.GetAll()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", "attachment; filename=subscriptions.csv")

	writer := csv.NewWriter(c.Writer)
	defer writer.Flush()

	// Write CSV header
	header := []string{"ID", "Name", "Category", "Cost", "Currency", "Schedule", "Schedule Interval", "Status", "Payment Method", "Autopay", "Account", "Start Date", "Renewal Date", "Cancellation Date", "Cancellation Notice Days", "URL", "Notes", "Usage", "Created At", "To Cancel", "To Cancel Reminder Days", "Customer Number", "Contract Number", "Minimum Term End", "Price Components"}
	writer.Write(header)

	// Write subscription data
	for _, sub := range subscriptions {
		categoryName := ""
		if sub.Category.Name != "" {
			categoryName = sub.Category.Name
		}
		currency := sub.OriginalCurrency
		if currency == "" {
			currency = h.settingsService.GetCurrency()
		}
		autopay := "unknown"
		if sub.Autopay != nil {
			autopay = strconv.FormatBool(*sub.Autopay)
		}
		record := []string{
			fmt.Sprintf("%d", sub.ID),
			csvText(sub.Name),
			csvText(categoryName),
			fmt.Sprintf("%.2f", sub.Cost),
			csvText(currency),
			sub.DisplaySchedule(),
			fmt.Sprintf("%d", sub.ScheduleInterval),
			sub.Status,
			csvText(sub.PaymentMethod),
			autopay,
			csvText(sub.Account),
			formatDate(sub.StartDate),
			formatDate(sub.RenewalDate),
			formatDate(sub.CancellationDate),
			strconv.Itoa(sub.CancellationNoticeDays),
			csvText(sub.URL),
			csvText(sub.Notes),
			csvText(sub.Usage),
			sub.CreatedAt.Format("2006-01-02 15:04:05"),
			strconv.FormatBool(sub.ToCancel),
			strconv.Itoa(sub.ToCancelReminderDays),
			csvText(sub.CustomerNumber),
			csvText(sub.ContractNumber),
			formatDate(sub.MinimumTermEnd),
			csvText(sub.PriceComponents.Text(currency)),
		}
		writer.Write(record)
	}
}

// csvText guards a free-text CSV cell against formula injection: a value that
// starts with = + - @ or a tab or carriage return is run as a formula by
// spreadsheet apps, so it gets a leading apostrophe, which they show as text.
func csvText(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}

// ExportJSON exports all subscriptions as JSON
func (h *SubscriptionHandler) ExportJSON(c *gin.Context) {
	subscriptions, err := h.service.GetAll()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", "attachment; filename=subscriptions.json")

	c.JSON(http.StatusOK, gin.H{
		"subscriptions": subscriptions,
		"exported_at":   time.Now(),
		"total_count":   len(subscriptions),
	})
}

// BackupData creates a complete backup of all data
func (h *SubscriptionHandler) BackupData(c *gin.Context) {
	subscriptions, err := h.service.GetAll()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	stats, err := h.getStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	backup := gin.H{
		"version":       "1.0",
		"backup_date":   time.Now(),
		"subscriptions": subscriptions,
		"stats":         stats,
		"total_count":   len(subscriptions),
	}

	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", "attachment; filename=subtrackr-backup.json")
	c.JSON(http.StatusOK, backup)
}

// RestoreData imports subscriptions from a backup JSON file
func (h *SubscriptionHandler) RestoreData(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 10<<20) // 10 MB limit

	file, _, err := c.Request.FormFile("backup_file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No backup file provided or file too large (max 10 MB)"})
		return
	}
	defer file.Close()

	var backup struct {
		Version       string            `json:"version"`
		Subscriptions []json.RawMessage `json:"subscriptions"`
	}

	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&backup); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid backup file format"})
		return
	}

	if len(backup.Subscriptions) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Backup file contains no subscriptions"})
		return
	}

	// Parse every entry before replace mode deletes anything. Entries from
	// backups without reminder_enabled keep reminders on.
	subs := make([]models.Subscription, len(backup.Subscriptions))
	for i, raw := range backup.Subscriptions {
		subs[i].ReminderEnabled = true
		if err := json.Unmarshal(raw, &subs[i]); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid backup file format"})
			return
		}
	}

	mode := c.PostForm("mode")
	if mode == "" {
		mode = "replace"
	}
	if mode != "replace" && mode != "merge" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid mode, must be 'replace' or 'merge'"})
		return
	}

	if mode == "replace" {
		existing, err := h.service.GetAll()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch existing data"})
			return
		}
		for _, sub := range existing {
			if err := h.service.Delete(sub.ID); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to clear existing data: %v", err)})
				return
			}
		}
	}

	categoryMap := make(map[string]uint)
	categories, _ := h.categoryService.GetAll()
	for _, cat := range categories {
		categoryMap[cat.Name] = cat.ID
	}

	imported := 0
	var errors []string
	for _, sub := range subs {
		if sub.Category.Name != "" {
			if catID, ok := categoryMap[sub.Category.Name]; ok {
				sub.CategoryID = catID
			} else {
				newCat := &models.Category{Name: sub.Category.Name}
				created, err := h.categoryService.Create(newCat)
				if err == nil {
					categoryMap[created.Name] = created.ID
					sub.CategoryID = created.ID
				}
			}
		}

		// Tag ids in the backup belong to the instance it came from, so link
		// tags by name after the subscription is created.
		tagNames := make([]string, len(sub.Tags))
		for i, tag := range sub.Tags {
			tagNames[i] = tag.Name
		}

		// The form and API limit these; a hand-edited backup is held to the same.
		sub.CustomerNumber = truncateReferenceNumber(sub.CustomerNumber)
		sub.ContractNumber = truncateReferenceNumber(sub.ContractNumber)
		sub.PriceComponents = sub.PriceComponents.NormalizeRestored()

		sub.ID = 0
		sub.Category = models.Category{}
		sub.Tags = nil
		sub.CreatedAt = time.Time{}
		sub.UpdatedAt = time.Time{}

		created, err := h.service.Create(&sub)
		if err != nil {
			errors = append(errors, fmt.Sprintf("Failed to import '%s': %v", sub.Name, err))
			continue
		}
		if len(tagNames) > 0 {
			if _, err := h.tagService.SetSubscriptionTags(created.ID, tagNames); err != nil {
				errors = append(errors, fmt.Sprintf("Failed to restore tags of '%s': %v", sub.Name, err))
			}
		}
		imported++
	}

	result := gin.H{
		"message":        fmt.Sprintf("Successfully imported %d subscriptions", imported),
		"imported_count": imported,
		"total_in_file":  len(backup.Subscriptions),
		"mode":           mode,
	}
	if len(errors) > 0 {
		result["errors"] = errors
		result["partial_success"] = true
		c.JSON(http.StatusMultiStatus, result)
		return
	}

	c.JSON(http.StatusOK, result)
}

// ImportWallos imports subscriptions from a Wallos "Export to JSON" file,
// complementing the CSV/JSON/iCal export and the backup restore paths.
func (h *SubscriptionHandler) ImportWallos(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 10<<20) // 10 MB limit

	file, _, err := c.Request.FormFile("wallos_file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No Wallos export file provided or file too large (max 10 MB)"})
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to read uploaded file"})
		return
	}

	subscriptions, warnings, err := service.NewWallosImportService().Parse(data)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(subscriptions) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":    "No importable subscriptions found in the Wallos export",
			"warnings": warnings,
		})
		return
	}

	mode := c.PostForm("mode")
	if mode == "" {
		mode = "merge"
	}
	if mode != "replace" && mode != "merge" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid mode, must be 'replace' or 'merge'"})
		return
	}

	if mode == "replace" {
		existing, err := h.service.GetAll()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch existing data"})
			return
		}
		for _, sub := range existing {
			if err := h.service.Delete(sub.ID); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to clear existing data: %v", err)})
				return
			}
		}
	}

	// Build a name->id map of existing categories, creating any that are missing.
	categoryMap := make(map[string]uint)
	categories, _ := h.categoryService.GetAll()
	for _, cat := range categories {
		categoryMap[cat.Name] = cat.ID
	}

	imported := 0
	errors := append([]string{}, warnings...)
	for _, sub := range subscriptions {
		if sub.OriginalCurrency == "" {
			sub.OriginalCurrency = h.settingsService.GetCurrency()
		}
		if sub.Category.Name != "" {
			if catID, ok := categoryMap[sub.Category.Name]; ok {
				sub.CategoryID = catID
			} else {
				newCat := &models.Category{Name: sub.Category.Name}
				if created, err := h.categoryService.Create(newCat); err == nil {
					categoryMap[created.Name] = created.ID
					sub.CategoryID = created.ID
				}
			}
		}

		// Reset associations/identity so GORM performs a clean insert.
		sub.ID = 0
		sub.Category = models.Category{}

		if _, err := h.service.Create(&sub); err != nil {
			errors = append(errors, fmt.Sprintf("Failed to import '%s': %v", sub.Name, err))
			continue
		}
		imported++
	}

	result := gin.H{
		"message":        fmt.Sprintf("Successfully imported %d subscriptions from Wallos", imported),
		"imported_count": imported,
		"total_in_file":  len(subscriptions) + len(warnings),
		"mode":           mode,
	}
	if len(errors) > 0 {
		result["errors"] = errors
		result["partial_success"] = true
		c.JSON(http.StatusMultiStatus, result)
		return
	}

	c.JSON(http.StatusOK, result)
}

// ClearAllData removes all subscription data
func (h *SubscriptionHandler) ClearAllData(c *gin.Context) {
	subscriptions, err := h.service.GetAll()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Delete all subscriptions
	for _, sub := range subscriptions {
		err := h.service.Delete(sub.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to delete subscription %d: %v", sub.ID, err)})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message":       "All subscription data has been cleared",
		"deleted_count": len(subscriptions),
	})
}

// Helper function to format date pointers
func formatDate(date *time.Time) string {
	if date == nil {
		return ""
	}
	return date.Format("2006-01-02")
}
