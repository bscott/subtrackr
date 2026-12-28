package handlers

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subtrackr/internal/models"
	"subtrackr/internal/service"
)

const electricityPrices = `[{"label":"Base fee","amount":101.28,"unit":"year"},{"label":"Unit price","amount":0.2430,"unit":"kWh","valid_from":"2027-01-01"}]`

var electricityComponents = models.PriceComponents{
	{Label: "Base fee", Amount: 101.28, Unit: "year"},
	{Label: "Unit price", Amount: 0.243, Unit: "kWh", ValidFrom: "2027-01-01"},
}

func decodeSubscription(t *testing.T, rec *httptest.ResponseRecorder, status int) models.Subscription {
	t.Helper()
	require.Equal(t, status, rec.Code, rec.Body.String())
	var sub models.Subscription
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &sub))
	return sub
}

// updated expects a successful update, which has no response body, and reads the
// subscription back.
func updated(t *testing.T, rec *httptest.ResponseRecorder, subscriptions *service.SubscriptionService, id uint) *models.Subscription {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	sub, err := subscriptions.GetByID(id)
	require.NoError(t, err)
	return sub
}

func TestPriceComponents_Form(t *testing.T) {
	_, router, subscriptions := newContractDetailsHandler(t)
	form := url.Values{"name": {"Electricity"}, "cost": {"40"}, "price_components": {electricityPrices}}
	created := decodeSubscription(t, postForm(router, http.MethodPost, "/api/subscriptions", form.Encode()), http.StatusCreated)
	assert.Equal(t, electricityComponents, created.PriceComponents)
	assert.Equal(t, 40.0, created.Cost)
	path := fmt.Sprintf("/api/subscriptions/%d", created.ID)

	kept := updated(t, postForm(router, http.MethodPut, path, "notes=unrelated"), subscriptions, created.ID)
	assert.Equal(t, "unrelated", kept.Notes)
	assert.Equal(t, electricityComponents, kept.PriceComponents, "a request without the field keeps the list")

	for _, bad := range []string{
		`nonsense`, `{"label":"x"}`, `[{"label":"x","unit":"kWh"}]`, `[{"label":"x","amount":null,"unit":"kWh"}]`,
		`[{"label":"x","amount":-1,"unit":"kWh"}]`, `[{"label":"","amount":1,"unit":"kWh"}]`,
		`[{"label":"x","amount":1,"unit":""}]`, `[{"label":"x","amount":1,"unit":"kWh","valid_from":"soon"}]`,
	} {
		rec := postForm(router, http.MethodPut, path, url.Values{"name": {"Changed"}, "price_components": {bad}}.Encode())
		assert.Equal(t, http.StatusBadRequest, rec.Code, bad)
	}
	stored, err := subscriptions.GetByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "Electricity", stored.Name, "a refused update changes nothing")
	assert.Equal(t, electricityComponents, stored.PriceComponents)

	for _, empty := range []string{"", "[]"} {
		updated(t, postForm(router, http.MethodPut, path, url.Values{"price_components": {electricityPrices}}.Encode()), subscriptions, created.ID)
		cleared := updated(t, postForm(router, http.MethodPut, path, url.Values{"price_components": {empty}}.Encode()), subscriptions, created.ID)
		assert.Empty(t, cleared.PriceComponents, "%q clears the list", empty)
	}
}

func TestPriceComponents_JSONAPI(t *testing.T) {
	_, router, subscriptions := newContractDetailsHandler(t)
	created := decodeSubscription(t, sendJSON(router, http.MethodPost, "/api/v1/subscriptions",
		`{"name":"Electricity","cost":40,"price_components":`+electricityPrices+`}`), http.StatusCreated)
	assert.Equal(t, electricityComponents, created.PriceComponents)
	path := fmt.Sprintf("/api/v1/subscriptions/%d", created.ID)

	kept := updated(t, sendJSON(router, http.MethodPut, path, `{"price_components":null}`), subscriptions, created.ID)
	assert.Equal(t, electricityComponents, kept.PriceComponents, "null keeps the list")
	assert.Equal(t, http.StatusBadRequest, sendJSON(router, http.MethodPut, path, `{"price_components":[{"label":"x","amount":"much","unit":"kWh"}]}`).Code)
	assert.Equal(t, http.StatusBadRequest, sendJSON(router, http.MethodPut, path, `{"price_components":{"label":"x"}}`).Code)
	cleared := updated(t, sendJSON(router, http.MethodPut, path, `{"price_components":[]}`), subscriptions, created.ID)
	assert.Empty(t, cleared.PriceComponents)
}

func TestPriceComponents_DuplicateExportAndRestore(t *testing.T) {
	_, router, subscriptions := newContractDetailsHandler(t)
	form := url.Values{"name": {"Electricity"}, "cost": {"40"}, "original_currency": {"EUR"}, "price_components": {electricityPrices}}
	created := decodeSubscription(t, postForm(router, http.MethodPost, "/api/subscriptions", form.Encode()), http.StatusCreated)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/export/csv", nil))
	records, err := csv.NewReader(rec.Body).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2)
	last := len(records[0]) - 1
	assert.Equal(t, "Price Components", records[0][last], "new columns go last")
	assert.Equal(t, "Base fee: 101.28 EUR/year; Unit price: 0.243 EUR/kWh from 2027-01-01", records[1][last])

	backup := httptest.NewRecorder()
	router.ServeHTTP(backup, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	require.Equal(t, http.StatusOK, backup.Code)

	copied := decodeSubscription(t, postForm(router, http.MethodPost, fmt.Sprintf("/api/subscriptions/%d/duplicate", created.ID), ""), http.StatusCreated)
	assert.Equal(t, electricityComponents, copied.PriceComponents)

	restore := func(data []byte) []models.Subscription {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("backup_file", "backup.json")
		require.NoError(t, err)
		_, err = part.Write(data)
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		req := httptest.NewRequest(http.MethodPost, "/api/restore", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		all, err := subscriptions.GetAll()
		require.NoError(t, err)
		return all
	}
	restored := restore(backup.Body.Bytes())
	require.Len(t, restored, 1)
	assert.Equal(t, electricityComponents, restored[0].PriceComponents)

	// A backup from before the field restores without components.
	restored = restore([]byte(`{"version":"1.0","subscriptions":[{"name":"Old","cost":1,"schedule":"Monthly","status":"Active"}]}`))
	require.Len(t, restored, 1)
	assert.Empty(t, restored[0].PriceComponents)
}
