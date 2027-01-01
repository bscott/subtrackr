package models

import (
	"fmt"
	"time"

	"github.com/dromara/carbon/v2"
	"gorm.io/gorm"
)

type Subscription struct {
	ID                             uint       `json:"id" gorm:"primaryKey"`
	Name                           string     `json:"name" gorm:"not null" validate:"required"`
	Label                          string     `json:"label" gorm:"size:120"` // Optional sub-label to distinguish multiple subs of the same service (e.g. domain name, family member)
	Cost                           float64    `json:"cost" gorm:"not null" validate:"gte=0"`
	OriginalCurrency               string     `json:"original_currency" gorm:"size:3;default:'USD'"`
	Schedule                       string     `json:"schedule" gorm:"not null" validate:"required,oneof=Monthly Annual Weekly Daily Quarterly"`
	Status                         string     `json:"status" gorm:"not null" validate:"required,oneof=Active Cancelled Paused Trial"`
	CategoryID                     uint       `json:"category_id"` // 0 means uncategorized, stored as NULL (see SubscriptionRepository)
	Category                       Category   `json:"category" gorm:"foreignKey:CategoryID"`
	Tags                           []Tag      `json:"tags" gorm:"many2many:subscription_tags;"`
	PaymentMethod                  string     `json:"payment_method" gorm:""`
	Autopay                        *bool      `json:"autopay" gorm:""` // nil means the payment mode has not been recorded
	Account                        string     `json:"account" gorm:""`
	CustomerNumber                 string     `json:"customer_number" gorm:"size:100"` // The provider's number for the customer; one customer number often covers several contracts
	ContractNumber                 string     `json:"contract_number" gorm:"size:100"` // The provider's number for this contract or policy
	StartDate                      *time.Time `json:"start_date" gorm:""`
	RenewalDate                    *time.Time `json:"renewal_date" gorm:""`
	CancellationDate               *time.Time `json:"cancellation_date" gorm:""`
	MinimumTermEnd                 *time.Time `json:"minimum_term_end" gorm:""` // First date the contract can end after its minimum term; until then cancel-by counts back from it
	URL                            string     `json:"url" gorm:""`
	IconURL                        string     `json:"icon_url" gorm:""` // URL to subscription icon/logo
	Notes                          string     `json:"notes" gorm:""`
	Usage                          string     `json:"usage" gorm:"" validate:"omitempty,oneof=High Medium Low None"`
	ScheduleInterval               int        `json:"schedule_interval" gorm:"default:1"`
	ShareCount                     int        `json:"share_count" gorm:"default:1"`              // Number of people splitting this subscription; 1 means not shared
	CancellationNoticeDays         int        `json:"cancellation_notice_days" gorm:"default:0"` // Days before renewal the provider requires cancellation notice; 0 = none
	ReminderEnabled                bool       `json:"reminder_enabled"`                          // No gorm default: GORM would turn an explicit false into true on Create. Create paths default it to true.
	DateCalculationVersion         int        `json:"date_calculation_version" gorm:"default:1"`
	LastReminderSent               *time.Time `json:"last_reminder_sent" gorm:""`              // Tracks when the last reminder was sent
	LastReminderRenewalDate        *time.Time `json:"last_reminder_renewal_date" gorm:""`      // Tracks which renewal date the last reminder was for
	LastReminderWindow             int        `json:"last_reminder_window" gorm:"default:-1"`  // Smallest days-until window we've already fired for the current renewal date; -1 = none yet
	LastCancellationReminderSent   *time.Time `json:"last_cancellation_reminder_sent" gorm:""` // Tracks when the last cancellation reminder was sent
	LastCancellationReminderDate   *time.Time `json:"last_cancellation_reminder_date" gorm:""` // Tracks which cancellation date the last reminder was for
	LastCancellationReminderWindow int        `json:"last_cancellation_reminder_window" gorm:"default:-1"`
	ToCancel                       bool       `json:"to_cancel" gorm:"default:false"`           // The user intends to cancel; an opt-in of its own, independent of the renewal reminder settings
	ToCancelReminderDays           int        `json:"to_cancel_reminder_days" gorm:"default:3"` // Days before the deadline to start reminding: 3, 5 or 14
	LastToCancelReminderSent       *time.Time `json:"last_to_cancel_reminder_sent" gorm:""`     // Tracks when the last to-cancel reminder was delivered
	LastToCancelReminderAnchor     *time.Time `json:"last_to_cancel_reminder_anchor" gorm:""`   // Tracks which deadline the last to-cancel reminder was for
	CreatedAt                      time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt                      time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

// HasAutopaySetting reports whether the payment mode has been recorded.
func (s Subscription) HasAutopaySetting() bool {
	return s.Autopay != nil
}

// AutopayEnabled reports whether the subscription is charged automatically.
func (s Subscription) AutopayEnabled() bool {
	return s.Autopay != nil && *s.Autopay
}

// HasCancellationNotice reports whether a cancellation notice period is set.
func (s Subscription) HasCancellationNotice() bool {
	return s.CancellationNoticeDays > 0
}

// MaxReferenceNumberLength is the longest customer or contract number accepted.
const MaxReferenceNumberLength = 100

// MinimumTermActiveAt reports whether the minimum term has not yet ended on
// now's calendar day. The term end is the date the contract would first renew
// after the term, so the term is over from that day on.
func (s Subscription) MinimumTermActiveAt(now time.Time) bool {
	return s.MinimumTermEnd != nil && calendarDaysUntil(*s.MinimumTermEnd, now) > 0
}

// MinimumTermActive reports whether the minimum term is still running today.
func (s Subscription) MinimumTermActive() bool {
	return s.MinimumTermActiveAt(time.Now())
}

// CancellationEffectiveDateAt returns the date a cancellation given at now would
// take effect, which is also the date the contract next extends if it is not
// cancelled: the end of the minimum term while that term is running, otherwise
// the renewal date. A term end before the next renewal does not hold the
// contract past it, so the later of the two applies.
func (s Subscription) CancellationEffectiveDateAt(now time.Time) *time.Time {
	if s.MinimumTermActiveAt(now) && (s.RenewalDate == nil || s.MinimumTermEnd.After(*s.RenewalDate)) {
		return s.MinimumTermEnd
	}
	return s.RenewalDate
}

// CancelsAtTermEnd reports whether a cancellation given today would take
// effect at the end of the minimum term rather than at a renewal, which is
// what the wording around the cancel-by date has to say.
func (s Subscription) CancelsAtTermEnd() bool {
	effective := s.CancellationEffectiveDate()
	return effective != nil && s.MinimumTermEnd != nil && s.MinimumTermActive() && effective.Equal(*s.MinimumTermEnd)
}

// CancellationEffectiveDate is CancellationEffectiveDateAt for the current time.
func (s Subscription) CancellationEffectiveDate() *time.Time {
	return s.CancellationEffectiveDateAt(time.Now())
}

// CancelByDateAt returns the last day the subscription can be cancelled before
// it extends (CancellationEffectiveDateAt minus the notice period), or nil when
// there is no such date or no notice period. While a minimum term is running the
// deadline counts back from the term end, and stays there once missed: an
// earlier cancellation would not take effect before the term ends. It must be
// derived on every call because AfterFind auto-rolls past renewal dates forward.
func (s Subscription) CancelByDateAt(now time.Time) *time.Time {
	if s.CancellationNoticeDays <= 0 {
		return nil
	}
	effective := s.CancellationEffectiveDateAt(now)
	if effective == nil {
		return nil
	}
	d := effective.AddDate(0, 0, -s.CancellationNoticeDays)
	return &d
}

// CancelByDate is CancelByDateAt for the current time.
func (s Subscription) CancelByDate() *time.Time {
	return s.CancelByDateAt(time.Now())
}

// UpcomingCancelByDate returns CancelByDate() only while the deadline has not
// yet passed (one day of grace covers scheduler/sender timing skew). Once the
// deadline is gone — including when the notice period equals or exceeds the
// billing cycle, which would otherwise leave the anchor permanently in the
// past — reminders fall back to the renewal date.
func (s Subscription) UpcomingCancelByDate() *time.Time {
	cancelBy := s.CancelByDate()
	if cancelBy == nil || time.Since(*cancelBy) > 24*time.Hour {
		return nil
	}
	return cancelBy
}

// ReminderAnchorDate returns the date renewal reminders are measured against:
// the cancel-by date while that deadline is still upcoming, otherwise the
// renewal date.
func (s Subscription) ReminderAnchorDate() *time.Time {
	if cancelBy := s.UpcomingCancelByDate(); cancelBy != nil {
		return cancelBy
	}
	return s.RenewalDate
}

// ReminderCycleDate identifies the renewal a renewal reminder belongs to, for
// deduplication: the date the upcoming cancel-by deadline protects against
// while there is one, otherwise the renewal date. Without a minimum term both
// are the renewal date. During a term it is the term end, which stays the same
// while the renewal date rolls forward each cycle, so a deadline is reminded of
// once and not again after every monthly renewal.
func (s Subscription) ReminderCycleDate() *time.Time {
	if s.UpcomingCancelByDate() != nil {
		return s.CancellationEffectiveDate()
	}
	return s.RenewalDate
}

// ClampCancellationNoticeDays normalizes a notice period to the supported 0-365
// range. All write paths (form, MCP, restore) must produce values in this range;
// the model hooks apply it as a final guarantee.
func ClampCancellationNoticeDays(v int) int {
	if v < 0 {
		return 0
	}
	if v > 365 {
		return 365
	}
	return v
}

// DefaultToCancelReminderDays is the reminder lead time when none has been chosen.
const DefaultToCancelReminderDays = 3

// ValidToCancelReminderDays reports whether v is a supported reminder lead time.
func ValidToCancelReminderDays(v int) bool {
	return v == 3 || v == 5 || v == 14
}

// NormalizeToCancel enforces the to-cancel invariants: the lead time is always
// a supported value, a Cancelled subscription has no intent left to act on, and
// withdrawing the intent forgets the delivered reminder so opting in again fires
// again. All write paths apply it; the model hooks apply it as a final guarantee.
func (s *Subscription) NormalizeToCancel() {
	if !ValidToCancelReminderDays(s.ToCancelReminderDays) {
		s.ToCancelReminderDays = DefaultToCancelReminderDays
	}
	if s.Status == "Cancelled" {
		s.ToCancel = false
	}
	if !s.ToCancel {
		s.LastToCancelReminderSent = nil
		s.LastToCancelReminderAnchor = nil
	}
}

// ToCancelDeadline returns the date a to-cancel reminder counts down to: the
// cancel-by date when a notice period is set, otherwise the date a cancellation
// takes effect (the renewal date, or the minimum term end while the term runs).
// A cancel-by date already in the past stays the deadline. It never falls back
// to the renewal date, because cancelling by then would no longer avoid the charge.
func (s Subscription) ToCancelDeadline() *time.Time {
	if cancelBy := s.CancelByDate(); cancelBy != nil {
		return cancelBy
	}
	return s.CancellationEffectiveDate()
}

// ToCancelEligible reports whether the subscription is opted in, in a status
// that can still be cancelled, and has a deadline to count down to.
func (s Subscription) ToCancelEligible() bool {
	return s.ToCancel && (s.Status == "Active" || s.Status == "Trial") && s.ToCancelDeadline() != nil
}

// ToCancelReminderDue returns the calendar days left until the deadline and
// whether a reminder should be sent at now: the subscription is eligible, the
// deadline is today or within the chosen lead time, and no reminder has been
// delivered for this deadline. Once the deadline has passed nothing is due until
// a renewal or an edit produces a new one.
func (s Subscription) ToCancelReminderDue(now time.Time) (int, bool) {
	if !s.ToCancelEligible() {
		return 0, false
	}
	deadline := s.ToCancelDeadline()
	daysLeft := calendarDaysUntil(*deadline, now)
	if daysLeft < 0 || daysLeft > s.ToCancelReminderDays {
		return daysLeft, false
	}
	if s.LastToCancelReminderAnchor != nil && s.LastToCancelReminderAnchor.Equal(*deadline) {
		return daysLeft, false
	}
	return daysLeft, true
}

// ToCancelDeadlineMissed reports whether the subscription is opted in but this
// cycle's deadline has already passed, so no reminder will be sent for it.
func (s Subscription) ToCancelDeadlineMissed() bool {
	return s.ToCancelEligible() && calendarDaysUntil(*s.ToCancelDeadline(), time.Now()) < 0
}

// calendarDaysUntil counts whole days between now's date and the target's date,
// each read in its own location. Dates entered in the form are midnight UTC, so
// comparing instants would call a deadline missed for most of its final day.
func calendarDaysUntil(target, now time.Time) int {
	ty, tm, td := target.Date()
	ny, nm, nd := now.Date()
	return int(time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC).Sub(time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

func (s *Subscription) effectiveInterval() int {
	if s.ScheduleInterval <= 0 {
		return 1
	}
	return s.ScheduleInterval
}

func (s *Subscription) effectiveShareCount() int {
	if s.ShareCount <= 0 {
		return 1
	}
	return s.ShareCount
}

// MyShareCost returns the user's share of the subscription cost per billing period.
// When ShareCount > 1, this is Cost / ShareCount; otherwise the full Cost.
func (s *Subscription) MyShareCost() float64 {
	return s.Cost / float64(s.effectiveShareCount())
}

// IsShared returns true when the subscription is split with at least one other person.
func (s *Subscription) IsShared() bool {
	return s.effectiveShareCount() > 1
}

// DisplaySchedule returns a human-friendly schedule label
func (s *Subscription) DisplaySchedule() string {
	interval := s.effectiveInterval()
	if interval == 1 {
		return s.Schedule
	}
	unit := map[string]string{
		"Daily": "Days", "Weekly": "Weeks", "Monthly": "Months",
		"Quarterly": "Quarters", "Annual": "Years",
	}
	if u, ok := unit[s.Schedule]; ok {
		return fmt.Sprintf("Every %d %s", interval, u)
	}
	return s.Schedule
}

// AnnualCost calculates the annual cost based on schedule, divided by ShareCount
// so reported spend reflects only the user's share of any split subscription.
func (s *Subscription) AnnualCost() float64 {
	interval := s.effectiveInterval()
	share := float64(s.effectiveShareCount())
	switch s.Schedule {
	case "Annual":
		return s.Cost / float64(interval) / share
	case "Quarterly":
		return s.Cost * 4 / float64(interval) / share
	case "Monthly":
		return s.Cost * 12 / float64(interval) / share
	case "Weekly":
		return s.Cost * 52 / float64(interval) / share
	case "Daily":
		return s.Cost * 365 / float64(interval) / share
	default:
		return s.Cost * 12 / float64(interval) / share
	}
}

// MonthlyCost calculates the monthly cost based on schedule, divided by ShareCount
// so reported spend reflects only the user's share of any split subscription.
func (s *Subscription) MonthlyCost() float64 {
	interval := s.effectiveInterval()
	share := float64(s.effectiveShareCount())
	switch s.Schedule {
	case "Annual":
		return s.Cost / (12 * float64(interval)) / share
	case "Quarterly":
		return s.Cost / (3 * float64(interval)) / share
	case "Monthly":
		return s.Cost / float64(interval) / share
	case "Weekly":
		return s.Cost * 4.33 / float64(interval) / share
	case "Daily":
		return s.Cost * 30.44 / float64(interval) / share
	default:
		return s.Cost / float64(interval) / share
	}
}

// DailyCost calculates the daily cost
func (s *Subscription) DailyCost() float64 {
	return s.MonthlyCost() / 30.44 // Average days per month
}

// IsHighCost determines if this is a high-cost subscription based on the threshold
func (s *Subscription) IsHighCost(threshold float64) bool {
	return s.MonthlyCost() > threshold
}

// BeforeCreate hook to set renewal date for active subscriptions
func (s *Subscription) BeforeCreate(tx *gorm.DB) error {
	s.CancellationNoticeDays = ClampCancellationNoticeDays(s.CancellationNoticeDays)
	s.NormalizeToCancel()
	if s.Status == "Active" && s.RenewalDate == nil {
		// Set renewal date based on schedule
		s.calculateNextRenewalDate()
	}
	return nil
}

// FillRenewalDateForPreview sets the renewal date an unsaved form would end up
// with: an active subscription without one gets the next date from its
// schedule, as on create, and a date that has passed moves to the next one, as
// on load. It writes nothing to the database.
func (s *Subscription) FillRenewalDateForPreview(now time.Time) {
	if s.Status != "Active" {
		return
	}
	if s.RenewalDate == nil || !s.RenewalDate.After(now) {
		s.calculateNextRenewalDate()
	}
}

// AfterFind hook to auto-update renewal date if it has passed (Issue #29)
// This ensures renewal dates are automatically updated when subscriptions are loaded
func (s *Subscription) AfterFind(tx *gorm.DB) error {
	// Auto-update renewal date if it has passed and subscription is active
	if s.RenewalDate != nil && s.Status == "Active" && s.ID > 0 {
		now := time.Now()
		if s.RenewalDate.Before(now) || s.RenewalDate.Equal(now) {
			// Renewal date has passed, calculate the next one
			oldRenewalDate := s.RenewalDate
			s.calculateNextRenewalDate()

			// Only update if the date actually changed to avoid unnecessary writes
			if s.RenewalDate != nil && !s.RenewalDate.Equal(*oldRenewalDate) {
				// Update only the renewal_date field using UpdateColumn to avoid triggering hooks
				// This prevents infinite recursion and only updates the specific field
				tx.Model(s).UpdateColumn("renewal_date", s.RenewalDate)
			}
		}
	}
	return nil
}

// BeforeUpdate hook to recalculate renewal date when schedule changes, start date changes, or date passes
func (s *Subscription) BeforeUpdate(tx *gorm.DB) error {
	s.CancellationNoticeDays = ClampCancellationNoticeDays(s.CancellationNoticeDays)
	s.NormalizeToCancel()
	// Get the original values to check for schedule or start date changes
	var original Subscription
	if err := tx.Model(&Subscription{}).Where("id = ?", s.ID).First(&original).Error; err == nil {
		// If schedule changed and status is Active, recalculate renewal date
		// Use start date if available to preserve billing anniversary
		if (original.Schedule != s.Schedule || original.ScheduleInterval != s.ScheduleInterval) && s.Status == "Active" {
			s.calculateNextRenewalDate()
		}

		// If start date changed and status is Active, recalculate renewal date
		// This ensures renewal dates update when start dates are modified
		if s.Status == "Active" {
			startDateChanged := false
			if original.StartDate == nil && s.StartDate != nil {
				// Start date was added
				startDateChanged = true
			} else if original.StartDate != nil && s.StartDate == nil {
				// Start date was removed
				startDateChanged = true
			} else if original.StartDate != nil && s.StartDate != nil {
				// Both exist, check if they're different
				if !original.StartDate.Equal(*s.StartDate) {
					startDateChanged = true
				}
			}

			if startDateChanged {
				s.calculateNextRenewalDate()
			}
		}
	}

	// Calculate if renewal date is nil and status is Active
	if s.RenewalDate == nil && s.Status == "Active" {
		s.calculateNextRenewalDate()
	}

	// Auto-update renewal date if it has passed (Issue #29)
	if s.RenewalDate != nil && s.Status == "Active" {
		now := time.Now()
		if s.RenewalDate.Before(now) || s.RenewalDate.Equal(now) {
			// Renewal date has passed, calculate the next one
			s.calculateNextRenewalDate()
		}
	}

	return nil
}

// calculateNextRenewalDate calculates the next renewal date based on schedule and version.
//
// Version Selection Logic:
// - V1 (default): Original calculation logic for backward compatibility
//   - All existing subscriptions use V1 unless explicitly migrated
//   - Uses standard Go time.AddDate() which may cause edge cases
//   - Example: Jan 31 + 1 month = Mar 3 (due to Feb having 28 days)
//
// - V2: Enhanced calculation using Carbon library for robust date arithmetic
//   - Must be explicitly set via DateCalculationVersion = 2
//   - Uses Carbon's AddMonthsNoOverflow/AddYearsNoOverflow for better handling
//   - Example: Jan 31 + 1 month = Feb 28 (preserves month-end semantics)
//   - Recommended for new subscriptions and can be migrated via migrate-dates command
func (s *Subscription) calculateNextRenewalDate() {
	// Without a start date, count on from the renewal date that passed. Counting
	// from today moved the billing day to the day the app was opened.
	if s.StartDate == nil && s.RenewalDate != nil && !s.RenewalDate.After(time.Now()) {
		next := *s
		next.StartDate = s.RenewalDate
		next.calculateNextRenewalDate()
		s.RenewalDate = next.RenewalDate
		return
	}

	// Use versioned calculation approach
	switch s.DateCalculationVersion {
	case 2:
		s.calculateNextRenewalDateV2()
	default:
		// Use V1 logic for backward compatibility
		s.calculateNextRenewalDateV1()
	}
}

// calculateNextRenewalDateV1 uses the original calculation logic
func (s *Subscription) calculateNextRenewalDateV1() {
	// If we have a start date, calculate renewal from start date
	// Otherwise, calculate from now
	if s.StartDate != nil {
		s.calculateNextRenewalDateFromStartDate()
	} else {
		s.calculateNextRenewalDateFromNow()
	}
}

// calculateNextRenewalDateV2 uses Carbon library for robust date handling
func (s *Subscription) calculateNextRenewalDateV2() {
	if s.StartDate == nil {
		s.calculateNextRenewalDateFromNowV2()
		return
	}

	interval := s.effectiveInterval()
	start := carbon.CreateFromStdTime(*s.StartDate)
	now := carbon.Now()

	switch s.Schedule {
	case "Monthly":
		current := start.Copy()
		for current.Lte(now) {
			current = current.AddMonthsNoOverflow(interval)
		}
		renewalDate := current.StdTime()
		s.RenewalDate = &renewalDate

	case "Quarterly":
		current := start.Copy()
		for current.Lte(now) {
			current = current.AddMonthsNoOverflow(3 * interval)
		}
		renewalDate := current.StdTime()
		s.RenewalDate = &renewalDate

	case "Annual":
		current := start.Copy()
		for current.Lte(now) {
			current = current.AddYearsNoOverflow(interval)
		}
		renewalDate := current.StdTime()
		s.RenewalDate = &renewalDate

	case "Weekly":
		current := start.Copy()
		for current.Lte(now) {
			current = current.AddWeeks(interval)
		}
		renewalDate := current.StdTime()
		s.RenewalDate = &renewalDate

	case "Daily":
		current := start.Copy()
		for current.Lte(now) {
			current = current.AddDays(interval)
		}
		renewalDate := current.StdTime()
		s.RenewalDate = &renewalDate

	default:
		current := start.Copy()
		for current.Lte(now) {
			current = current.AddMonthsNoOverflow(interval)
		}
		renewalDate := current.StdTime()
		s.RenewalDate = &renewalDate
	}
}

// calculateNextRenewalDateFromStartDate calculates the next renewal date from start date
func (s *Subscription) calculateNextRenewalDateFromStartDate() {
	if s.StartDate == nil {
		s.calculateNextRenewalDateFromNow()
		return
	}

	interval := s.effectiveInterval()
	var renewalDate time.Time
	baseDate := *s.StartDate
	now := time.Now()

	switch s.Schedule {
	case "Annual":
		years := interval
		for {
			renewalDate = baseDate.AddDate(years, 0, 0)
			if renewalDate.After(now) {
				break
			}
			years += interval
		}
	case "Quarterly":
		startDay := baseDate.Day()
		startYear := baseDate.Year()
		startMonth := int(baseDate.Month())
		step := 3 * interval
		periods := 1

		for {
			totalMonths := startMonth + (periods * step) - 1
			targetYear := startYear + totalMonths/12
			targetMonth := time.Month((totalMonths % 12) + 1)
			lastDay := time.Date(targetYear, targetMonth+1, 0, 0, 0, 0, 0, baseDate.Location()).Day()
			targetDay := startDay
			if startDay > lastDay {
				targetDay = lastDay
			}
			renewalDate = time.Date(targetYear, targetMonth, targetDay,
				baseDate.Hour(), baseDate.Minute(), baseDate.Second(),
				baseDate.Nanosecond(), baseDate.Location())
			if renewalDate.After(now) {
				break
			}
			periods++
		}
	case "Monthly":
		startDay := baseDate.Day()
		startYear := baseDate.Year()
		startMonth := int(baseDate.Month())
		periods := 1

		for {
			totalMonths := startMonth + (periods * interval) - 1
			targetYear := startYear + totalMonths/12
			targetMonth := time.Month((totalMonths % 12) + 1)
			lastDay := time.Date(targetYear, targetMonth+1, 0, 0, 0, 0, 0, baseDate.Location()).Day()
			targetDay := startDay
			if startDay > lastDay {
				targetDay = lastDay
			}
			renewalDate = time.Date(targetYear, targetMonth, targetDay,
				baseDate.Hour(), baseDate.Minute(), baseDate.Second(),
				baseDate.Nanosecond(), baseDate.Location())
			if renewalDate.After(now) {
				break
			}
			periods++
		}
	case "Weekly":
		weeks := interval
		for {
			renewalDate = baseDate.AddDate(0, 0, weeks*7)
			if renewalDate.After(now) {
				break
			}
			weeks += interval
		}
	case "Daily":
		days := interval
		for {
			renewalDate = baseDate.AddDate(0, 0, days)
			if renewalDate.After(now) {
				break
			}
			days += interval
		}
	default:
		startDay := baseDate.Day()
		startYear := baseDate.Year()
		startMonth := int(baseDate.Month())
		periods := 1

		for {
			totalMonths := startMonth + (periods * interval) - 1
			targetYear := startYear + totalMonths/12
			targetMonth := time.Month((totalMonths % 12) + 1)
			lastDay := time.Date(targetYear, targetMonth+1, 0, 0, 0, 0, 0, baseDate.Location()).Day()
			targetDay := startDay
			if startDay > lastDay {
				targetDay = lastDay
			}
			renewalDate = time.Date(targetYear, targetMonth, targetDay,
				baseDate.Hour(), baseDate.Minute(), baseDate.Second(),
				baseDate.Nanosecond(), baseDate.Location())
			if renewalDate.After(now) {
				break
			}
			periods++
		}
	}

	s.RenewalDate = &renewalDate
}

// calculateNextRenewalDateFromNow calculates the next renewal date from current time
func (s *Subscription) calculateNextRenewalDateFromNow() {
	interval := s.effectiveInterval()
	var renewalDate time.Time
	baseDate := time.Now()

	switch s.Schedule {
	case "Annual":
		renewalDate = baseDate.AddDate(interval, 0, 0)
	case "Quarterly":
		renewalDate = baseDate.AddDate(0, 3*interval, 0)
	case "Monthly":
		renewalDate = baseDate.AddDate(0, interval, 0)
	case "Weekly":
		renewalDate = baseDate.AddDate(0, 0, 7*interval)
	case "Daily":
		renewalDate = baseDate.AddDate(0, 0, interval)
	default:
		renewalDate = baseDate.AddDate(0, interval, 0)
	}
	s.RenewalDate = &renewalDate
}

// calculateNextRenewalDateFromNowV2 calculates renewal date from now using Carbon
func (s *Subscription) calculateNextRenewalDateFromNowV2() {
	interval := s.effectiveInterval()
	now := carbon.Now()

	switch s.Schedule {
	case "Annual":
		renewalDate := now.AddYearsNoOverflow(interval).StdTime()
		s.RenewalDate = &renewalDate
	case "Quarterly":
		renewalDate := now.AddMonthsNoOverflow(3 * interval).StdTime()
		s.RenewalDate = &renewalDate
	case "Monthly":
		renewalDate := now.AddMonthsNoOverflow(interval).StdTime()
		s.RenewalDate = &renewalDate
	case "Weekly":
		renewalDate := now.AddWeeks(interval).StdTime()
		s.RenewalDate = &renewalDate
	case "Daily":
		renewalDate := now.AddDays(interval).StdTime()
		s.RenewalDate = &renewalDate
	default:
		renewalDate := now.AddMonthsNoOverflow(interval).StdTime()
		s.RenewalDate = &renewalDate
	}
}

// Stats represents aggregated subscription statistics
type Stats struct {
	TotalMonthlySpend          float64                       `json:"total_monthly_spend"`
	TotalAnnualSpend           float64                       `json:"total_annual_spend"`
	ActiveSubscriptions        int                           `json:"active_subscriptions"`
	CancelledSubscriptions     int                           `json:"cancelled_subscriptions"`
	TotalSaved                 float64                       `json:"total_saved"`
	MonthlySaved               float64                       `json:"monthly_saved"`
	UpcomingRenewals           int                           `json:"upcoming_renewals"`
	CategorySpending           map[string]float64            `json:"category_spending"`
	ConversionComplete         bool                          `json:"conversion_complete"`
	ConversionRateStale        bool                          `json:"conversion_rate_stale"`
	ConversionRateDate         time.Time                     `json:"conversion_rate_date"`
	TotalsByCurrency           map[string]CurrencyTotals     `json:"totals_by_currency"`
	CategorySpendingByCurrency map[string]map[string]float64 `json:"category_spending_by_currency"`
}

type CurrencyTotals struct {
	TotalMonthlySpend      float64 `json:"total_monthly_spend"`
	TotalAnnualSpend       float64 `json:"total_annual_spend"`
	TotalSaved             float64 `json:"total_saved"`
	MonthlySaved           float64 `json:"monthly_saved"`
	ActiveSubscriptions    int     `json:"active_subscriptions"`
	CancelledSubscriptions int     `json:"cancelled_subscriptions"`
}
