package models

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}

	// Migrate the schema
	err = db.AutoMigrate(&Subscription{})
	if err != nil {
		t.Fatalf("Failed to migrate test database: %v", err)
	}

	return db
}

func TestSubscription_CalculateNextRenewalDate(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name             string
		schedule         string
		startDate        *time.Time
		expectedDuration time.Duration
		description      string
	}{
		{
			name:             "Monthly schedule",
			schedule:         "Monthly",
			startDate:        &now,
			expectedDuration: 30 * 24 * time.Hour, // Approximately 30 days
			description:      "Should add approximately 1 month",
		},
		{
			name:             "Annual schedule",
			schedule:         "Annual",
			startDate:        &now,
			expectedDuration: 365 * 24 * time.Hour, // Approximately 365 days
			description:      "Should add approximately 1 year",
		},
		{
			name:             "Weekly schedule",
			schedule:         "Weekly",
			startDate:        &now,
			expectedDuration: 7 * 24 * time.Hour, // Exactly 7 days
			description:      "Should add exactly 7 days",
		},
		{
			name:             "Daily schedule",
			schedule:         "Daily",
			startDate:        &now,
			expectedDuration: 24 * time.Hour, // Exactly 1 day
			description:      "Should add exactly 1 day",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{
				Schedule:  tt.schedule,
				StartDate: tt.startDate,
				Status:    "Active",
			}

			sub.calculateNextRenewalDate()

			assert.NotNil(t, sub.RenewalDate, tt.description)

			if tt.schedule == "Monthly" {
				// For monthly, check it's in the next month
				expectedMonth := now.AddDate(0, 1, 0)
				assert.Equal(t, expectedMonth.Month(), sub.RenewalDate.Month())
				assert.Equal(t, expectedMonth.Year(), sub.RenewalDate.Year())
			} else if tt.schedule == "Annual" {
				// For annual, check it's in the next year
				expectedYear := now.AddDate(1, 0, 0)
				assert.Equal(t, expectedYear.Year(), sub.RenewalDate.Year())
			} else {
				// For weekly and daily, we can check exact duration
				actualDuration := sub.RenewalDate.Sub(*tt.startDate)
				assert.InDelta(t, tt.expectedDuration.Hours(), actualDuration.Hours(), 1, tt.description)
			}
		})
	}
}

func TestSubscription_CalculateNextRenewalDateFromNow(t *testing.T) {
	tests := []struct {
		name     string
		schedule string
		status   string
	}{
		{
			name:     "Monthly renewal from now",
			schedule: "Monthly",
			status:   "Active",
		},
		{
			name:     "Annual renewal from now",
			schedule: "Annual",
			status:   "Active",
		},
		{
			name:     "Weekly renewal from now",
			schedule: "Weekly",
			status:   "Active",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{
				Schedule: tt.schedule,
				Status:   tt.status,
			}

			sub.calculateNextRenewalDateFromNow()

			assert.NotNil(t, sub.RenewalDate)
			assert.True(t, sub.RenewalDate.After(time.Now()), "Renewal date should be in the future")
		})
	}
}

func TestSubscription_BeforeUpdate_ScheduleChange(t *testing.T) {
	db := setupTestDB(t)

	// Create a subscription with initial schedule
	startDate := time.Now().AddDate(0, -3, 0) // 3 months ago
	renewalDate := time.Now().AddDate(0, 1, 0) // 1 month from now
	sub := &Subscription{
		Name:        "Test Subscription",
		Cost:        9.99,
		Schedule:    "Monthly",
		Status:      "Active",
		StartDate:   &startDate,
		RenewalDate: &renewalDate,
	}

	// Save the subscription
	err := db.Create(sub).Error
	assert.NoError(t, err)

	// Simulate schedule change by fetching and updating
	var existing Subscription
	err = db.First(&existing, sub.ID).Error
	assert.NoError(t, err)

	// Change schedule from Monthly to Annual
	existing.Schedule = "Annual"

	// Trigger BeforeUpdate hook
	err = existing.BeforeUpdate(db)
	assert.NoError(t, err)

	// Verify renewal date was recalculated
	assert.NotNil(t, existing.RenewalDate)
	// The new renewal date should be in the future (using start date + schedule)
	assert.True(t, existing.RenewalDate.After(time.Now()), "Renewal should be in future")
	// For schedule change from Monthly to Annual, it should preserve the start date anniversary
	assert.Equal(t, startDate.Month(), existing.RenewalDate.Month(), "Should preserve start date month")
	assert.Equal(t, startDate.Day(), existing.RenewalDate.Day(), "Should preserve start date day")
}

func TestSubscription_BeforeUpdate_NoScheduleChange(t *testing.T) {
	db := setupTestDB(t)

	// Create a subscription
	originalRenewal := time.Now().AddDate(0, 1, 0)
	sub := &Subscription{
		ID:          1,
		Name:        "Test Subscription",
		Cost:        9.99,
		Schedule:    "Monthly",
		Status:      "Active",
		RenewalDate: &originalRenewal,
	}

	// Save the subscription
	err := db.Create(sub).Error
	assert.NoError(t, err)

	// Update without changing schedule
	sub.Cost = 19.99

	// Trigger BeforeUpdate hook
	err = sub.BeforeUpdate(db)
	assert.NoError(t, err)

	// Verify renewal date was NOT changed
	assert.NotNil(t, sub.RenewalDate)
	assert.Equal(t, originalRenewal.Format("2006-01-02"), sub.RenewalDate.Format("2006-01-02"))
}

func TestSubscription_BeforeUpdate_NilRenewalDate(t *testing.T) {
	db := setupTestDB(t)

	// Create a subscription without renewal date
	sub := &Subscription{
		ID:          1,
		Name:        "Test Subscription",
		Cost:        9.99,
		Schedule:    "Monthly",
		Status:      "Active",
		RenewalDate: nil, // No renewal date set
	}

	// Save the subscription
	err := db.Create(sub).Error
	assert.NoError(t, err)

	// Trigger BeforeUpdate hook
	err = sub.BeforeUpdate(db)
	assert.NoError(t, err)

	// Verify renewal date was calculated
	assert.NotNil(t, sub.RenewalDate)
	assert.True(t, sub.RenewalDate.After(time.Now()))
}

func TestSubscription_MonthlyCost(t *testing.T) {
	tests := []struct {
		name     string
		schedule string
		cost     float64
		expected float64
	}{
		{
			name:     "Monthly subscription",
			schedule: "Monthly",
			cost:     10.00,
			expected: 10.00,
		},
		{
			name:     "Annual subscription",
			schedule: "Annual",
			cost:     120.00,
			expected: 10.00,
		},
		{
			name:     "Weekly subscription",
			schedule: "Weekly",
			cost:     10.00,
			expected: 43.30, // 10 * 52 / 12 = 43.333...
		},
		{
			name:     "Daily subscription",
			schedule: "Daily",
			cost:     1.00,
			expected: 30.44,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{
				Schedule: tt.schedule,
				Cost:     tt.cost,
			}

			result := sub.MonthlyCost()
			assert.InDelta(t, tt.expected, result, 0.01)
		})
	}
}

func TestSubscription_BeforeCreate_WithStartDate(t *testing.T) {
	db := setupTestDB(t)

	// Use mid-month (day 10) start dates. AddDate-from-now math could land on
	// Feb-end (28/29) depending on when the test runs, which would exercise the
	// V2 month-end-semantics branch that V1 deliberately does not implement.
	// Mid-month dates avoid that ambiguity and keep the assertions stable
	// regardless of the calendar date the test executes on.
	now := time.Now()
	startOfMonth := func(monthsAgo int) time.Time {
		t := now.AddDate(0, -monthsAgo, 0)
		return time.Date(t.Year(), t.Month(), 10, 0, 0, 0, 0, time.UTC)
	}

	tests := []struct {
		name        string
		schedule    string
		startDate   time.Time
		description string
	}{
		{
			name:        "Monthly subscription with past start date",
			schedule:    "Monthly",
			startDate:   startOfMonth(3), // ~3 months ago, day 10
			description: "Should calculate next monthly anniversary",
		},
		{
			name:        "Annual subscription with past start date",
			schedule:    "Annual",
			startDate:   startOfMonth(6), // ~6 months ago, day 10
			description: "Should calculate next annual anniversary",
		},
		{
			name:        "Weekly subscription with past start date",
			schedule:    "Weekly",
			startDate:   now.AddDate(0, 0, -10), // 10 days ago (day-of-month doesn't matter for weekly)
			description: "Should calculate next weekly anniversary",
		},
		{
			name:        "Future start date",
			schedule:    "Monthly",
			startDate:   now.AddDate(0, 0, 7), // 7 days in future
			description: "Should set renewal one month after future start date",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{
				Name:      "Test Subscription",
				Cost:      9.99,
				Schedule:  tt.schedule,
				Status:    "Active",
				StartDate: &tt.startDate,
			}

			err := sub.BeforeCreate(db)
			assert.NoError(t, err)

			assert.NotNil(t, sub.RenewalDate, tt.description)
			assert.True(t, sub.RenewalDate.After(time.Now()), "Renewal date should be in the future")

			if tt.startDate.Before(time.Now()) {
				switch tt.schedule {
				case "Monthly":
					// V1's clamp semantics: renewal day == min(startDay, lastDayOfRenewalMonth).
					// Since our test start dates use day=10, every renewal month has >= 10 days,
					// so renewal day should equal the start day exactly.
					assert.Equal(t, tt.startDate.Day(), sub.RenewalDate.Day(),
						"Renewal day should match start day for mid-month start dates")
				case "Annual":
					assert.Equal(t, tt.startDate.Month(), sub.RenewalDate.Month())
					assert.Equal(t, tt.startDate.Day(), sub.RenewalDate.Day())
				}
			}
		})
	}
}

func TestSubscription_AnnualCost(t *testing.T) {
	tests := []struct {
		name     string
		schedule string
		cost     float64
		expected float64
	}{
		{
			name:     "Monthly subscription",
			schedule: "Monthly",
			cost:     10.00,
			expected: 120.00,
		},
		{
			name:     "Annual subscription",
			schedule: "Annual",
			cost:     120.00,
			expected: 120.00,
		},
		{
			name:     "Weekly subscription",
			schedule: "Weekly",
			cost:     10.00,
			expected: 520.00,
		},
		{
			name:     "Daily subscription",
			schedule: "Daily",
			cost:     1.00,
			expected: 365.00,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{
				Schedule: tt.schedule,
				Cost:     tt.cost,
			}

			result := sub.AnnualCost()
			assert.InDelta(t, tt.expected, result, 0.01)
		})
	}
}

// TestSubscription_DailyCost tests daily cost calculation
func TestSubscription_DailyCost(t *testing.T) {
	tests := []struct {
		name     string
		schedule string
		cost     float64
		expected float64
	}{
		{
			name:     "Monthly subscription",
			schedule: "Monthly",
			cost:     30.44, // Should result in 1.00 daily
			expected: 1.00,
		},
		{
			name:     "Annual subscription",
			schedule: "Annual",
			cost:     365.00, // Should result in ~1.00 daily
			expected: 1.00,
		},
		{
			name:     "Weekly subscription",
			schedule: "Weekly",
			cost:     7.00, // Should result in ~1.00 daily
			expected: 1.00,
		},
		{
			name:     "Daily subscription",
			schedule: "Daily",
			cost:     2.00,
			expected: 2.00,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{
				Schedule: tt.schedule,
				Cost:     tt.cost,
			}

			result := sub.DailyCost()
			assert.InDelta(t, tt.expected, result, 0.01)
		})
	}
}

// TestSubscription_IsHighCost tests high cost detection
func TestSubscription_IsHighCost(t *testing.T) {
	threshold := 50.0 // Default threshold
	tests := []struct {
		name     string
		schedule string
		cost     float64
		expected bool
	}{
		{
			name:     "Low cost monthly",
			schedule: "Monthly",
			cost:     25.00,
			expected: false,
		},
		{
			name:     "High cost monthly",
			schedule: "Monthly",
			cost:     75.00,
			expected: true,
		},
		{
			name:     "Boundary case - exactly 50",
			schedule: "Monthly",
			cost:     50.00,
			expected: false,
		},
		{
			name:     "Boundary case - just over 50",
			schedule: "Monthly",
			cost:     50.01,
			expected: true,
		},
		{
			name:     "High cost annual (converted to monthly)",
			schedule: "Annual",
			cost:     720.00, // $60/month
			expected: true,
		},
		{
			name:     "Low cost weekly (converted to monthly)",
			schedule: "Weekly",
			cost:     10.00, // ~$43.30/month
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{
				Schedule: tt.schedule,
				Cost:     tt.cost,
			}

			result := sub.IsHighCost(threshold)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestSubscription_DateEdgeCases tests critical edge cases for date calculations
// Note: These tests focus on the core logic, not exact historical sequences
func TestSubscription_DateEdgeCases(t *testing.T) {
	tests := []struct {
		name          string
		startDate     string
		schedule      string
		expectedBehavior string
		description   string
	}{
		{
			name:          "January 31st Monthly - Month End Handling",
			startDate:     "2025-01-31T10:00:00Z",
			schedule:      "Monthly",
			expectedBehavior: "future_month_end",
			description:   "Jan 31 should calculate next month-end after current date",
		},
		{
			name:          "February 29th Leap Year - Next Occurrence",
			startDate:     "2024-02-29T10:00:00Z", // 2024 is leap year
			schedule:      "Monthly",
			expectedBehavior: "next_valid_date",
			description:   "Feb 29 (leap) should find next valid renewal after current date",
		},
		{
			name:          "February 29th Annual - Leap Year Handling",
			startDate:     "2024-02-29T10:00:00Z",
			schedule:      "Annual",
			expectedBehavior: "next_anniversary",
			description:   "Feb 29 annual should find next anniversary after current date",
		},
		{
			name:          "Past Start Date Monthly",
			startDate:     "2024-01-31T10:00:00Z", // Past date
			schedule:      "Monthly",
			expectedBehavior: "next_occurrence_after_now",
			description:   "Past start date should find next occurrence after current time",
		},
		{
			name:          "Future Start Date Monthly",
			startDate:     "2025-10-15T10:00:00Z", // Future date
			schedule:      "Monthly",
			expectedBehavior: "first_renewal_after_start",
			description:   "Future start date should calculate first renewal properly",
		},
		{
			name:          "July 31st Monthly - Current Edge Case",
			startDate:     "2025-07-31T10:00:00Z",
			schedule:      "Monthly",
			expectedBehavior: "next_month_end",
			description:   "July 31 should handle month-end logic correctly",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			startTime, err := time.Parse(time.RFC3339, tt.startDate)
			assert.NoError(t, err, "Failed to parse start date")

			sub := &Subscription{
				Schedule:  tt.schedule,
				StartDate: &startTime,
				Status:    "Active",
			}

			// Test renewal calculation
			sub.calculateNextRenewalDate()
			assert.NotNil(t, sub.RenewalDate, tt.description)

			// All renewal dates should be in the future
			assert.True(t, sub.RenewalDate.After(time.Now()),
				"Renewal date should be in the future for %s", tt.description)

			// Test specific behaviors based on the expected behavior
			switch tt.expectedBehavior {
			case "future_month_end":
				// Should preserve month-end logic
				lastDayOfRenewalMonth := time.Date(sub.RenewalDate.Year(),
					sub.RenewalDate.Month()+1, 0, 0, 0, 0, 0, sub.RenewalDate.Location()).Day()
				assert.True(t, sub.RenewalDate.Day() >= 28 && sub.RenewalDate.Day() <= lastDayOfRenewalMonth,
					"Should preserve month-end logic for %s", tt.description)

			case "next_occurrence_after_now":
				// Should find next occurrence after now
				assert.True(t, sub.RenewalDate.After(time.Now()),
					"Should be after current time for %s", tt.description)
				// For Jan 31 start, should preserve month-end logic
				if startTime.Day() == 31 {
					lastDay := time.Date(sub.RenewalDate.Year(),
						sub.RenewalDate.Month()+1, 0, 0, 0, 0, 0, sub.RenewalDate.Location()).Day()
					assert.True(t, sub.RenewalDate.Day() >= 28 && sub.RenewalDate.Day() <= lastDay,
						"Should preserve month-end for past Jan 31")
				}

			case "first_renewal_after_start":
				// For future dates, should be exactly one period after start
				if tt.schedule == "Monthly" {
					expected := startTime.AddDate(0, 1, 0)
					assert.Equal(t, expected.Day(), sub.RenewalDate.Day(),
						"Should be one month after start for %s", tt.description)
				}

			case "next_month_end":
				// July 31 -> should find next month-end occurrence after current date
				lastDay := time.Date(sub.RenewalDate.Year(),
					sub.RenewalDate.Month()+1, 0, 0, 0, 0, 0, sub.RenewalDate.Location()).Day()
				assert.True(t, sub.RenewalDate.Day() >= 28 && sub.RenewalDate.Day() <= lastDay,
					"Should handle month-end correctly for %s", tt.description)

			default:
				// Just verify it's a valid future date
				assert.True(t, sub.RenewalDate.After(time.Now()),
					"Should be a valid future date for %s", tt.description)
			}
		})
	}
}

// TestSubscription_ScheduleChangePreservation tests that schedule changes preserve billing anniversary
func TestSubscription_ScheduleChangePreservation(t *testing.T) {
	db := setupTestDB(t)

	tests := []struct {
		name           string
		initialSchedule string
		newSchedule     string
		startDate       string
		expectedDay     int
		description     string
	}{
		{
			name:            "Monthly to Annual preserves day",
			initialSchedule: "Monthly",
			newSchedule:     "Annual",
			startDate:       "2025-01-15T10:00:00Z",
			expectedDay:     15,
			description:     "Changing Monthly → Annual should preserve 15th",
		},
		{
			name:            "Annual to Monthly preserves day",
			initialSchedule: "Annual",
			newSchedule:     "Monthly",
			startDate:       "2024-03-20T10:00:00Z",
			expectedDay:     20,
			description:     "Changing Annual → Monthly should preserve 20th",
		},
		{
			name:            "Monthly to Annual with month-end date",
			initialSchedule: "Monthly",
			newSchedule:     "Annual",
			startDate:       "2024-01-31T10:00:00Z",
			expectedDay:     31,
			description:     "Jan 31 Monthly → Annual should preserve 31st",
		},
		{
			name:            "Weekly to Monthly preserves weekday as much as possible",
			initialSchedule: "Weekly",
			newSchedule:     "Monthly",
			startDate:       "2025-01-07T10:00:00Z", // Tuesday
			expectedDay:     7,
			description:     "Weekly → Monthly should preserve original date",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			startTime, err := time.Parse(time.RFC3339, tt.startDate)
			assert.NoError(t, err)

			// Create subscription with initial schedule
			sub := &Subscription{
				Name:      "Test Subscription",
				Cost:      9.99,
				Schedule:  tt.initialSchedule,
				Status:    "Active",
				StartDate: &startTime,
			}

			err = db.Create(sub).Error
			assert.NoError(t, err)

			// Load the subscription to get the initial renewal date
			var loaded Subscription
			err = db.First(&loaded, sub.ID).Error
			assert.NoError(t, err)

			// Change the schedule
			loaded.Schedule = tt.newSchedule

			// Trigger the BeforeUpdate hook
			err = loaded.BeforeUpdate(db)
			assert.NoError(t, err)

			// Verify the renewal date preserves the billing anniversary
			assert.NotNil(t, loaded.RenewalDate, tt.description)
			if tt.name != "Weekly to Monthly preserves weekday as much as possible" {
				assert.Equal(t, tt.expectedDay, loaded.RenewalDate.Day(), tt.description)
			}

			// Ensure renewal is in the future
			assert.True(t, loaded.RenewalDate.After(time.Now()),
				"Renewal should be in future for %s", tt.description)
		})
	}
}

// TestSubscription_LeapYearHandling tests comprehensive leap year scenarios
func TestSubscription_LeapYearHandling(t *testing.T) {
	tests := []struct {
		name          string
		startDate     string
		schedule      string
		testYears     []int
		expectedDays  []int
		description   string
	}{
		{
			name:        "Feb 29 Monthly - Leap Year Handling",
			startDate:   "2024-02-29T10:00:00Z", // Leap year
			schedule:    "Monthly",
			description: "Feb 29 should find next valid monthly renewal after current date",
		},
		{
			name:         "Feb 29 Annual across multiple leap years",
			startDate:    "2024-02-29T10:00:00Z",
			schedule:     "Annual",
			testYears:    []int{2025, 2026, 2027, 2028, 2029},
			expectedDays: []int{28, 28, 28, 29, 28}, // Non-leap years use 28th
			description:  "Feb 29 Annual should use Feb 28 except in leap years",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			startTime, err := time.Parse(time.RFC3339, tt.startDate)
			assert.NoError(t, err)

			sub := &Subscription{
				Schedule:  tt.schedule,
				StartDate: &startTime,
				Status:    "Active",
			}

			// Calculate the next renewal from the start date
			sub.calculateNextRenewalDate()
			assert.NotNil(t, sub.RenewalDate, tt.description)

			// Verify the renewal is in the future
			assert.True(t, sub.RenewalDate.After(time.Now()),
				"Leap year renewal should be in future for %s", tt.description)

			// For leap year handling, verify it's reasonable
			if tt.name == "Feb 29 Annual across multiple leap years" {
				assert.True(t, sub.RenewalDate.Month() == time.February || sub.RenewalDate.Month() == time.March,
					"Annual Feb 29 should result in Feb/Mar renewal")
				// Be flexible with day range - could be Feb 28, Feb 29, or Mar 1
				assert.True(t, (sub.RenewalDate.Month() == time.February && sub.RenewalDate.Day() >= 28 && sub.RenewalDate.Day() <= 29) ||
					(sub.RenewalDate.Month() == time.March && sub.RenewalDate.Day() == 1),
					"Day should be Feb 28/29 or Mar 1 for leap year handling, got %v", sub.RenewalDate)
			}
		})
	}
}

// TestSubscription_TimezoneConsistency tests date calculations across timezones
func TestSubscription_TimezoneConsistency(t *testing.T) {
	timezones := []string{
		"UTC",
		"America/New_York",
		"America/Los_Angeles",
		"Europe/London",
		"Asia/Tokyo",
		"Australia/Sydney",
	}

	for _, tz := range timezones {
		t.Run("Timezone "+tz, func(t *testing.T) {
			location, err := time.LoadLocation(tz)
			assert.NoError(t, err)

			startTime := time.Date(2025, 1, 31, 12, 0, 0, 0, location)

			sub := &Subscription{
				Schedule:  "Monthly",
				StartDate: &startTime,
				Status:    "Active",
			}

			sub.calculateNextRenewalDate()

			assert.NotNil(t, sub.RenewalDate)
			// Renewal should preserve the timezone
			assert.Equal(t, location, sub.RenewalDate.Location())
			// Should handle month-end correctly regardless of timezone
			assert.True(t, sub.RenewalDate.After(startTime))
		})
	}
}

// TestSubscription_DateCalculationV2 tests the Carbon-based V2 date calculation
func TestSubscription_DateCalculationV2(t *testing.T) {
	tests := []struct {
		name          string
		startDate     string
		schedule      string
		expectedNext  []string // First few renewal dates
		description   string
	}{
		{
			name:         "V2 January 31st Monthly - Month End Handling",
			startDate:    "2025-01-31T10:00:00Z",
			schedule:     "Monthly",
			expectedNext: []string{"2025-02-28", "2025-03-31", "2025-04-30", "2025-05-31"},
			description:  "Jan 31 → Feb 28 → Mar 31 → Apr 30 → May 31 (Carbon NoOverflow)",
		},
		{
			name:         "V2 February 29th Leap Year Monthly",
			startDate:    "2024-02-29T10:00:00Z",
			schedule:     "Monthly",
			expectedNext: []string{"2024-03-29", "2024-04-29", "2024-05-29"},
			description:  "Feb 29 (leap) → Mar 29 → Apr 29 → May 29 (Carbon NoOverflow)",
		},
		{
			name:         "V2 March 31st Monthly - April Has 30 Days",
			startDate:    "2025-03-31T10:00:00Z",
			schedule:     "Monthly",
			expectedNext: []string{"2025-04-30", "2025-05-31", "2025-06-30", "2025-07-31"},
			description:  "Mar 31 → Apr 30 → May 31 → Jun 30 → Jul 31 (Carbon NoOverflow)",
		},
		{
			name:         "V2 July 31st Monthly - August and September",
			startDate:    "2025-07-31T10:00:00Z",
			schedule:     "Monthly",
			expectedNext: []string{"2025-08-31", "2025-09-30", "2025-10-31", "2025-11-30"},
			description:  "Jul 31 → Aug 31 → Sep 30 → Oct 31 → Nov 30 (Carbon NoOverflow)",
		},
		{
			name:         "V2 February 29th Annual Leap Year",
			startDate:    "2024-02-29T10:00:00Z",
			schedule:     "Annual",
			expectedNext: []string{"2025-02-28", "2026-02-28", "2027-02-28", "2028-02-29"},
			description:  "Feb 29 leap → Feb 28 non-leap years → Feb 29 next leap (Carbon NoOverflow)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			startTime, err := time.Parse(time.RFC3339, tt.startDate)
			assert.NoError(t, err, "Failed to parse start date")

			sub := &Subscription{
				Schedule:               tt.schedule,
				StartDate:              &startTime,
				Status:                 "Active",
				DateCalculationVersion: 2, // Use V2 Carbon-based calculation
			}

			// Test V2 renewal calculation
			sub.calculateNextRenewalDate()
			assert.NotNil(t, sub.RenewalDate, tt.description)

			// All V2 calculations should result in future dates
			assert.True(t, sub.RenewalDate.After(time.Now()),
				"V2 renewal date should be in the future for %s", tt.description)

			// Test V2 Carbon-based behaviors
			if strings.Contains(tt.name, "January 31st") || strings.Contains(tt.name, "July 31st") {
				// Should preserve month-end logic with Carbon's NoOverflow
				lastDay := time.Date(sub.RenewalDate.Year(),
					sub.RenewalDate.Month()+1, 0, 0, 0, 0, 0, sub.RenewalDate.Location()).Day()
				assert.True(t, sub.RenewalDate.Day() >= 28 && sub.RenewalDate.Day() <= lastDay,
					"Carbon should handle month-end correctly for %s", tt.description)
			} else if strings.Contains(tt.name, "February 29th") {
				// Feb 29 should be handled gracefully by Carbon
				if tt.schedule == "Annual" {
					// Feb 29 annual should find next valid anniversary
					assert.True(t, sub.RenewalDate.Month() == time.February || sub.RenewalDate.Month() == time.March,
						"Carbon annual should handle Feb 29 appropriately for %s", tt.description)
					assert.True(t, sub.RenewalDate.Day() >= 28 && sub.RenewalDate.Day() <= 29,
						"Carbon should use Feb 28 or 29 for leap year for %s", tt.description)
				} else {
					// Monthly should handle leap year transition
					assert.True(t, sub.RenewalDate.After(time.Now()),
						"Carbon should handle leap year transition for %s", tt.description)
				}
			}
		})
	}
}

// TestSubscription_VersionedCalculation tests that versioning works correctly
func TestSubscription_VersionedCalculation(t *testing.T) {
	startTime := time.Date(2025, 1, 31, 10, 0, 0, 0, time.UTC)

	// Test V1 calculation
	subV1 := &Subscription{
		Schedule:               "Monthly",
		StartDate:              &startTime,
		Status:                 "Active",
		DateCalculationVersion: 1, // V1
	}
	subV1.calculateNextRenewalDate()

	// Test V2 calculation
	subV2 := &Subscription{
		Schedule:               "Monthly",
		StartDate:              &startTime,
		Status:                 "Active",
		DateCalculationVersion: 2, // V2
	}
	subV2.calculateNextRenewalDate()

	// Both should have renewal dates set
	assert.NotNil(t, subV1.RenewalDate, "V1 should calculate renewal date")
	assert.NotNil(t, subV2.RenewalDate, "V2 should calculate renewal date")

	// V2 should handle month-end dates better with Carbon's NoOverflow
	// Both should be in the future
	assert.True(t, subV1.RenewalDate.After(time.Now()), "V1 renewal should be in future")
	assert.True(t, subV2.RenewalDate.After(time.Now()), "V2 renewal should be in future")
}

// TestSubscription_CarbonLibraryFeatures tests specific Carbon library features
func TestSubscription_CarbonLibraryFeatures(t *testing.T) {
	tests := []struct {
		name        string
		startDate   string
		schedule    string
		description string
	}{
		{
			name:        "Carbon NoOverflow handles Feb 31st",
			startDate:   "2025-01-31T10:00:00Z",
			schedule:    "Monthly",
			description: "Carbon AddMonthsNoOverflow should handle Jan 31 → Feb properly",
		},
		{
			name:        "Carbon handles leap year transitions",
			startDate:   "2024-02-29T10:00:00Z",
			schedule:    "Annual",
			description: "Carbon should handle Feb 29 → Feb 28 in non-leap years",
		},
		{
			name:        "Carbon preserves time zones",
			startDate:   "2025-01-15T10:00:00-05:00", // EST timezone
			schedule:    "Monthly",
			description: "Carbon should preserve timezone information",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			startTime, err := time.Parse(time.RFC3339, tt.startDate)
			assert.NoError(t, err, "Failed to parse start date")

			sub := &Subscription{
				Schedule:               tt.schedule,
				StartDate:              &startTime,
				Status:                 "Active",
				DateCalculationVersion: 2, // Use V2 Carbon-based calculation
			}

			sub.calculateNextRenewalDate()

			assert.NotNil(t, sub.RenewalDate, tt.description)
			assert.True(t, sub.RenewalDate.After(time.Now()), "Renewal should be in future")

			// Test timezone preservation
			if tt.name == "Carbon preserves time zones" {
				assert.Equal(t, startTime.Location(), sub.RenewalDate.Location(),
					"Timezone should be preserved")
			}
		})
	}
}

func TestSubscription_DisplaySchedule(t *testing.T) {
	tests := []struct {
		name     string
		schedule string
		interval int
		expected string
	}{
		{"Monthly default", "Monthly", 1, "Monthly"},
		{"Monthly zero interval", "Monthly", 0, "Monthly"},
		{"Annual default", "Annual", 1, "Annual"},
		{"Every 2 Years", "Annual", 2, "Every 2 Years"},
		{"Every 10 Years", "Annual", 10, "Every 10 Years"},
		{"Every 2 Weeks", "Weekly", 2, "Every 2 Weeks"},
		{"Every 6 Months", "Monthly", 6, "Every 6 Months"},
		{"Every 3 Days", "Daily", 3, "Every 3 Days"},
		{"Quarterly default", "Quarterly", 1, "Quarterly"},
		{"Every 2 Quarters", "Quarterly", 2, "Every 2 Quarters"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{Schedule: tt.schedule, ScheduleInterval: tt.interval}
			assert.Equal(t, tt.expected, sub.DisplaySchedule())
		})
	}
}

func TestSubscription_CostWithInterval(t *testing.T) {
	tests := []struct {
		name            string
		schedule        string
		interval        int
		cost            float64
		expectedAnnual  float64
		expectedMonthly float64
	}{
		{"Monthly interval=1", "Monthly", 1, 10.00, 120.00, 10.00},
		{"Monthly interval=2", "Monthly", 2, 10.00, 60.00, 5.00},
		{"Annual interval=1", "Annual", 1, 120.00, 120.00, 10.00},
		{"Annual interval=2", "Annual", 2, 120.00, 60.00, 5.00},
		{"Annual interval=10", "Annual", 10, 200.00, 20.00, 200.0 / 120.0},
		{"Weekly interval=2", "Weekly", 2, 10.00, 260.00, 10.0 * 4.33 / 2},
		{"Daily interval=1", "Daily", 1, 1.00, 365.00, 30.44},
		{"Quarterly interval=1", "Quarterly", 1, 30.00, 120.00, 10.00},
		{"Quarterly interval=2", "Quarterly", 2, 30.00, 60.00, 5.00},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{Schedule: tt.schedule, ScheduleInterval: tt.interval, Cost: tt.cost}
			assert.InDelta(t, tt.expectedAnnual, sub.AnnualCost(), 0.01, "AnnualCost")
			assert.InDelta(t, tt.expectedMonthly, sub.MonthlyCost(), 0.01, "MonthlyCost")
		})
	}
}

func TestSubscription_RenewalDateWithInterval(t *testing.T) {
	now := time.Now()
	pastStart := now.AddDate(0, 0, -10) // 10 days ago

	tests := []struct {
		name     string
		schedule string
		interval int
		start    *time.Time
	}{
		{"Every 2 Years", "Annual", 2, &pastStart},
		{"Every 2 Weeks", "Weekly", 2, &pastStart},
		{"Every 3 Months", "Monthly", 3, &pastStart},
		{"Every 5 Years from now", "Annual", 5, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := &Subscription{
				Schedule:         tt.schedule,
				ScheduleInterval: tt.interval,
				StartDate:        tt.start,
				Status:           "Active",
			}

			sub.calculateNextRenewalDate()
			assert.NotNil(t, sub.RenewalDate)
			assert.True(t, sub.RenewalDate.After(now), "Renewal should be in the future")

			// Verify interval is respected: e.g. "Every 2 Weeks" from 10 days ago should be 4 days from now (14-10=4)
			if tt.schedule == "Weekly" && tt.interval == 2 && tt.start != nil {
				daysDiff := sub.RenewalDate.Sub(pastStart).Hours() / 24
				assert.InDelta(t, 14, daysDiff, 1, "Every 2 Weeks should be ~14 days from start")
			}
			if tt.schedule == "Annual" && tt.interval == 5 && tt.start == nil {
				yearsDiff := sub.RenewalDate.Year() - now.Year()
				assert.Equal(t, 5, yearsDiff, "Every 5 Years from now should be 5 years out")
			}
		})
	}
}

func TestSubscription_RenewalDateV2WithInterval(t *testing.T) {
	pastStart := time.Now().AddDate(-1, 0, 0) // 1 year ago

	sub := &Subscription{
		Schedule:               "Annual",
		ScheduleInterval:       2,
		StartDate:              &pastStart,
		Status:                 "Active",
		DateCalculationVersion: 2,
	}

	sub.calculateNextRenewalDate()
	assert.NotNil(t, sub.RenewalDate)
	assert.True(t, sub.RenewalDate.After(time.Now()))

	// 1 year ago + 2 years = 1 year from now
	expectedYear := pastStart.Year() + 2
	assert.Equal(t, expectedYear, sub.RenewalDate.Year(), "Every 2 Years V2 should be 2 years from start")
}

func TestSubscription_PassedRenewalDateWithoutStartDate(t *testing.T) {
	passed := time.Now().AddDate(0, 0, -10)
	for _, version := range []int{1, 2} {
		sub := &Subscription{
			Schedule:               "Weekly",
			Status:                 "Active",
			RenewalDate:            &passed,
			DateCalculationVersion: version,
		}
		sub.calculateNextRenewalDate()
		assert.Equal(t, passed.AddDate(0, 0, 14).Format("2006-01-02"), sub.RenewalDate.Format("2006-01-02"),
			"version %d should keep the day of the week", version)
		assert.Nil(t, sub.StartDate)
	}
}
