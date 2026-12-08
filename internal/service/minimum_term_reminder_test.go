package service

import (
	"testing"
	"time"

	"subtrackr/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// During a minimum term the renewal reminder counts down to the term deadline.
// After it is sent, the monthly renewal rolling forward must not send it again:
// the reminder belongs to the term end, which has not changed.
func TestRenewalReminder_MinimumTermDeadlineSentOnceAcrossRenewals(t *testing.T) {
	settings, subs := newReminderRunnerFixture(t)
	require.NoError(t, settings.SetBoolSetting("renewal_reminders", true))
	require.NoError(t, settings.SetIntSetting("reminder_days", 7))

	day := time.Now().UTC().Truncate(24 * time.Hour)
	renewal := day.AddDate(0, 0, 2)
	term := day.AddDate(0, 0, 40)
	created, err := subs.Create(&models.Subscription{
		Name: "Mobile", Cost: 20, Schedule: "Monthly", Status: "Active", ReminderEnabled: true,
		RenewalDate: &renewal, MinimumTermEnd: &term, CancellationNoticeDays: 35,
	})
	require.NoError(t, err)

	due, err := subs.GetSubscriptionsNeedingReminders([]int{7})
	require.NoError(t, err)
	require.Len(t, due, 1, "the term deadline is 5 days away")
	for _, daysUntil := range due {
		assert.InDelta(t, 5, daysUntil, 1, "measured against the term deadline, not the renewal in 2 days")
	}

	channel := &fakeChannel{name: "f", configured: true}
	assert.Equal(t, 1, NewNotificationDispatcher(settings, channel).RunRenewalReminders(subs).Sent)
	stored := reload(t, subs, created.ID)
	require.NotNil(t, stored.LastReminderRenewalDate)
	assert.True(t, stored.LastReminderRenewalDate.Equal(term), "the delivery is recorded against the term end")

	// The monthly renewal passes and the date rolls forward; the term deadline
	// is still the same, so nothing is due.
	rolled := renewal.AddDate(0, 1, 0)
	stored.RenewalDate = &rolled
	_, err = subs.Update(stored.ID, stored)
	require.NoError(t, err)
	again, err := subs.GetSubscriptionsNeedingReminders([]int{7})
	require.NoError(t, err)
	assert.Empty(t, again)

	// Moving the term end is a new deadline, which reminds again.
	stored = reload(t, subs, created.ID)
	moved := term.AddDate(0, 0, 1)
	stored.MinimumTermEnd = &moved
	_, err = subs.Update(stored.ID, stored)
	require.NoError(t, err)
	again, err = subs.GetSubscriptionsNeedingReminders([]int{7})
	require.NoError(t, err)
	assert.Len(t, again, 1)
}

// A send that raced an edit of the term end is not recorded, as for the other
// fields the reminder depends on.
func TestReminderRunners_StaleSendNotRecordedAfterTermEndEdit(t *testing.T) {
	edit := func(t *testing.T, subs *SubscriptionService, id uint) {
		stored := reload(t, subs, id)
		term := time.Now().UTC().AddDate(2, 0, 0)
		stored.MinimumTermEnd = &term
		_, err := subs.Update(id, stored)
		require.NoError(t, err)
	}

	t.Run("renewal", func(t *testing.T) {
		settings, subs := newReminderRunnerFixture(t)
		require.NoError(t, settings.SetBoolSetting("renewal_reminders", true))
		require.NoError(t, settings.SetIntSetting("reminder_days", 7))
		renewal := time.Now().AddDate(0, 0, 3)
		created, err := subs.Create(&models.Subscription{Name: "R", Cost: 1, Schedule: "Monthly", Status: "Active", RenewalDate: &renewal, ReminderEnabled: true})
		require.NoError(t, err)
		channel := &editingChannel{fakeChannel: fakeChannel{name: "e", configured: true}, onSend: func() { edit(t, subs, created.ID) }}
		assert.Equal(t, 1, NewNotificationDispatcher(settings, channel).RunRenewalReminders(subs).Sent)
		assert.Nil(t, reload(t, subs, created.ID).LastReminderSent)
	})

	t.Run("to-cancel", func(t *testing.T) {
		_, _, subs, channel, d := newToCancelFixture(t)
		sub := createToCancel(t, subs, "Active", 2, 0, 3)
		channel.onSend = func() { edit(t, subs, sub.ID) }
		d.runToCancelRemindersAt(subs, time.Now())
		assert.Nil(t, reload(t, subs, sub.ID).LastToCancelReminderAnchor)
	})
}

func TestReminderWording_MinimumTerm(t *testing.T) {
	settings := newPushTestSettings(t)
	require.NoError(t, settings.SetDateFormat("DD/MM/YYYY"))
	sub := toCancelMessageSubscription()
	sub.Name = "S"
	renewal := time.Now().UTC().AddDate(0, 0, 10).Truncate(24 * time.Hour)
	term := renewal.AddDate(1, 0, 0)
	sub.RenewalDate, sub.MinimumTermEnd = &renewal, &term
	long := settings.GetGoDateFormatLong()

	content := buildToCancelReminderContent(sub, 3, settings)
	assert.Equal(t, "You planned to cancel S. Cancel by "+term.AddDate(0, 0, -7).Format(long)+
		" (3 days left) to end it when its minimum term ends on "+term.Format(long)+".", content.Lead)
	message := toCancelReminderMessage(sub, content, settings)
	assert.Contains(t, message, "Minimum Term Ends: "+term.Format(long))

	sub.CancellationNoticeDays = 0
	content = buildToCancelReminderContent(sub, 3, settings)
	assert.Equal(t, "You planned to cancel S. Cancel before its minimum term ends on "+term.Format(long)+" (3 days left).", content.Lead)
	assert.Empty(t, content.CancelBy)

	sub.CancellationNoticeDays = 7
	renewalMessage := renewalReminderMessage(sub, buildRenewalReminderContent(sub, 3, settings), settings)
	assert.Contains(t, renewalMessage, "Minimum Term Ends: "+term.Format(long))
	assert.Contains(t, renewalMessage, "Cancel By: "+term.AddDate(0, 0, -7).Format(long))
	assert.Contains(t, renewalMessage, "if you don't want it to extend past its minimum term.")

	_, body, err := NewEmailService(settings).renderToCancelReminder(sub, 3)
	require.NoError(t, err)
	assert.Contains(t, body, "Minimum Term Ends:")
	assertNoSecrets(t, body)

	sub.MinimumTermEnd = nil
	content = buildToCancelReminderContent(sub, 3, settings)
	assert.Contains(t, content.Lead, "to stop it renewing on", "without a term the wording is unchanged")
	assert.Empty(t, content.TermEnd)

	// A Trial with a term but no renewal date has no renewal line to print.
	sub.RenewalDate, sub.MinimumTermEnd = nil, &term
	message = toCancelReminderMessage(sub, buildToCancelReminderContent(sub, 3, settings), settings)
	assert.NotContains(t, message, "Renewal Date:")
}
