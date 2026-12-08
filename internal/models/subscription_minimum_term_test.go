package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func day(s string) *time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return &d
}

func dayString(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format("2006-01-02")
}

// The example from #171: a monthly contract started 2026-01-01 with a 24-month
// minimum term and 30 days notice must be cancelled by 2027-12-02.
func TestCancelByDateAt_MinimumTerm(t *testing.T) {
	tests := []struct {
		name       string
		now        string
		renewal    string
		termEnd    string
		notice     int
		wantCancel string
		wantEffect string
	}{
		{"issue example, early in the term", "2026-05-15", "2026-06-01", "2028-01-01", 30, "2027-12-02", "2028-01-01"},
		{"no term keeps the renewal rule", "2026-05-15", "2026-06-01", "", 30, "2026-05-02", "2026-06-01"},
		{"deadline missed but term still running stays at the term deadline", "2027-12-20", "2028-01-01", "2028-01-01", 30, "2027-12-02", "2028-01-01"},
		{"term deadline missed, renewal before the term end", "2027-12-10", "2027-12-11", "2028-01-01", 30, "2027-12-02", "2028-01-01"},
		{"term ends today: the renewal rule applies again", "2028-01-01", "2028-02-01", "2028-01-01", 30, "2028-01-02", "2028-02-01"},
		{"term long over", "2029-03-10", "2029-04-01", "2028-01-01", 30, "2029-03-02", "2029-04-01"},
		{"no notice period: no cancel-by date, but the term still holds", "2026-05-15", "2026-06-01", "2028-01-01", 0, "", "2028-01-01"},
		{"term end before the next renewal does not hold it back", "2026-05-15", "2026-09-01", "2026-07-01", 14, "2026-08-18", "2026-09-01"},
		{"term without a renewal date", "2026-05-15", "", "2028-01-01", 30, "2027-12-02", "2028-01-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sub := Subscription{CancellationNoticeDays: tt.notice}
			if tt.renewal != "" {
				sub.RenewalDate = day(tt.renewal)
			}
			if tt.termEnd != "" {
				sub.MinimumTermEnd = day(tt.termEnd)
			}
			now := day(tt.now).Add(15 * time.Hour)
			assert.Equal(t, tt.wantCancel, dayString(sub.CancelByDateAt(now)))
			assert.Equal(t, tt.wantEffect, dayString(sub.CancellationEffectiveDateAt(now)))
		})
	}
}

func TestMinimumTermActiveAt_IsCalendarDayBased(t *testing.T) {
	sub := Subscription{MinimumTermEnd: day("2028-01-01")}
	lastEvening := time.Date(2027, 12, 31, 23, 30, 0, 0, time.UTC)
	assert.True(t, sub.MinimumTermActiveAt(lastEvening), "the term runs through the day before its end")
	assert.False(t, sub.MinimumTermActiveAt(day("2028-01-01").Add(time.Minute)))
	assert.False(t, Subscription{}.MinimumTermActiveAt(lastEvening), "no term set")
}

// Wording that says "minimum term ends" is only right when a cancellation
// given today would take effect then.
func TestCancelsAtTermEnd(t *testing.T) {
	future := time.Now().UTC().AddDate(0, 3, 0).Truncate(24 * time.Hour)
	later := future.AddDate(1, 0, 0)
	past := future.AddDate(-2, 0, 0)

	assert.True(t, Subscription{RenewalDate: &future, MinimumTermEnd: &later}.CancelsAtTermEnd())
	assert.False(t, Subscription{RenewalDate: &future}.CancelsAtTermEnd(), "no term")
	assert.False(t, Subscription{RenewalDate: &future, MinimumTermEnd: &past}.CancelsAtTermEnd(), "term over")
	assert.False(t, Subscription{RenewalDate: &later, MinimumTermEnd: &future}.CancelsAtTermEnd(), "term ends before the next renewal")
}

// Without a notice period a to-cancel reminder counts down to the date a
// cancellation takes effect, which during a term is its end, not the next
// monthly renewal that cancelling would not avoid.
func TestToCancelDeadline_MinimumTermWithoutNotice(t *testing.T) {
	renewal := time.Now().UTC().AddDate(0, 0, 10).Truncate(24 * time.Hour)
	term := renewal.AddDate(1, 0, 0)
	sub := Subscription{RenewalDate: &renewal, MinimumTermEnd: &term}
	require.NotNil(t, sub.ToCancelDeadline())
	assert.True(t, sub.ToCancelDeadline().Equal(term))

	sub.MinimumTermEnd = nil
	assert.True(t, sub.ToCancelDeadline().Equal(renewal), "without a term the renewal date stays the deadline")
}

// Renewal reminders are deduplicated per cycle. During a term the cycle is the
// term end, which stays put while the renewal date rolls forward each month.
func TestReminderCycleDate(t *testing.T) {
	renewal := time.Now().UTC().AddDate(0, 0, 10).Truncate(24 * time.Hour)
	term := renewal.AddDate(0, 2, 0)

	plain := Subscription{RenewalDate: &renewal, CancellationNoticeDays: 5}
	assert.True(t, plain.ReminderCycleDate().Equal(renewal), "without a term it is the renewal date, as before")

	withTerm := Subscription{RenewalDate: &renewal, CancellationNoticeDays: 5, MinimumTermEnd: &term}
	assert.True(t, withTerm.ReminderCycleDate().Equal(term))
	rolled := renewal.AddDate(0, 1, 0)
	withTerm.RenewalDate = &rolled
	assert.True(t, withTerm.ReminderCycleDate().Equal(term), "a monthly roll does not start a new cycle")

	missed := Subscription{RenewalDate: &renewal, CancellationNoticeDays: 90, MinimumTermEnd: &term}
	assert.Nil(t, missed.UpcomingCancelByDate(), "the term deadline is already past")
	assert.True(t, missed.ReminderCycleDate().Equal(renewal), "once it is missed, reminders follow the renewals again")
}
