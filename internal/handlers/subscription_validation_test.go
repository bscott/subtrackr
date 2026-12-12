package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"subtrackr/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validCreateForm() url.Values {
	return url.Values{"name": {"Netflix"}, "cost": {"9.99"}, "schedule": {"Monthly"}, "status": {"Active"}}
}

func TestCreateSubscription_RejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		field   string
		value   string
		message string
	}{
		{"empty name", "name", "", "Name is required."},
		{"blank name", "name", "   ", "Name is required."},
		{"negative cost", "cost", "-5", "Cost must not be negative."},
		{"cost not a number", "cost", "free", "Cost must be a number."},
		{"NaN cost", "cost", "NaN", "Cost must be a number."},
		{"infinite cost", "cost", "Inf", "Cost must be a number."},
		{"unknown schedule", "schedule", "Fortnightly", "Schedule must be one of"},
		{"unknown status", "status", "Bogus", "Status must be one of"},
		{"unknown usage", "usage", "Sometimes", "Usage must be one of"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, router, subs := newContractDetailsHandler(t)
			form := validCreateForm()
			form.Set(tt.field, tt.value)
			rec := postForm(router, http.MethodPost, "/api/subscriptions", form.Encode())
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), tt.message)
			all, err := subs.GetAll()
			require.NoError(t, err)
			assert.Empty(t, all, "nothing is stored")
		})
	}
}

func TestCreateSubscription_AcceptsZeroCostAnyCaseAndDefaults(t *testing.T) {
	_, router, _ := newContractDetailsHandler(t)

	rec := postForm(router, http.MethodPost, "/api/subscriptions",
		"name=Free+tier&cost=0&schedule=annual&status=TRIAL&usage=low")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created models.Subscription
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	assert.Zero(t, created.Cost)
	assert.Equal(t, "Annual", created.Schedule)
	assert.Equal(t, "Trial", created.Status)
	assert.Equal(t, "Low", created.Usage)

	// Leaving out the schedule and status gives the form's defaults.
	rec = postForm(router, http.MethodPost, "/api/subscriptions", "name=Bare&cost=1")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	assert.Equal(t, "Monthly", created.Schedule)
	assert.Equal(t, "Active", created.Status)
	assert.Empty(t, created.Usage)
}

func TestUpdateSubscription_ValidatesOnlyWhatIsSent(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	created := createViaForm(t, router, "")
	path := "/api/subscriptions/" + strconv.Itoa(int(created.ID))

	for _, body := range []string{"status=Bogus", "name=", "cost=-1", "schedule=Yearly", "usage=Often"} {
		rec := postForm(router, http.MethodPut, path, body)
		assert.Equal(t, http.StatusBadRequest, rec.Code, body)
	}
	stored, err := subs.GetByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "Active", stored.Status)
	assert.Equal(t, "S", stored.Name)
	assert.Equal(t, 5.0, stored.Cost)

	// A value stored before validation existed does not block other edits.
	stored.Usage = "legacy"
	_, err = subs.Update(stored.ID, stored)
	require.NoError(t, err)
	rec := postForm(router, http.MethodPut, path, "notes=still+editable")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// The edit form posts every field back, including an old unlisted value:
	// that is not a change, so it does not block the save. Changing it is checked.
	stored, err = subs.GetByID(created.ID)
	require.NoError(t, err)
	stored.Schedule = "yearly"
	_, err = subs.Update(stored.ID, stored)
	require.NoError(t, err)
	rec = postForm(router, http.MethodPut, path, "name=S&cost=5&schedule=yearly&status=Active&usage=legacy&notes=full+form")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = postForm(router, http.MethodPut, path, "schedule=Fortnightly")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	rec = postForm(router, http.MethodPut, path, "schedule=Annual&usage=")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = postForm(router, http.MethodPut, path, "status=paused&cost=0")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	stored, err = subs.GetByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "Paused", stored.Status)
	assert.Zero(t, stored.Cost)
}
