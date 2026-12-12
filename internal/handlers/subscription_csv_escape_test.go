package handlers

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCSVText(t *testing.T) {
	for in, want := range map[string]string{
		"":                  "",
		"Netflix":           "Netflix",
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+1 555":            "'+1 555",
		"-2+3":              "'-2+3",
		"@SUM(A1)":          "'@SUM(A1)",
		"\t=1":              "'\t=1",
		"\r=1":              "'\r=1",
		"a=b":               "a=b",
		"K-1":               "K-1",
	} {
		assert.Equal(t, want, csvText(in), "%q", in)
	}
}

// Free-text fields that a spreadsheet would run as a formula are exported as
// text; numbers and dates the export writes itself are left alone.
func TestExportCSV_EscapesFormulaText(t *testing.T) {
	_, router, _ := newContractDetailsHandler(t)
	form := url.Values{
		"name": {"=cmd|' /C calc'!A0"}, "cost": {"5"}, "schedule": {"Monthly"}, "status": {"Active"},
		"payment_method": {"+card"}, "account": {"@me"}, "url": {"=HYPERLINK(\"http://x\")"},
		"notes": {"-1+1"}, "customer_number": {"=K"}, "contract_number": {"V-1"},
		"renewal_date": {"2030-01-01"}, "original_currency": {"=X"},
	}
	rec := postForm(router, http.MethodPost, "/api/subscriptions", form.Encode())
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/export/csv", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	records, err := csv.NewReader(rec.Body).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2)

	row := map[string]string{}
	for i, column := range records[0] {
		row[column] = records[1][i]
	}
	assert.Equal(t, "'=cmd|' /C calc'!A0", row["Name"])
	assert.Equal(t, "'+card", row["Payment Method"])
	assert.Equal(t, "'@me", row["Account"])
	assert.Equal(t, "'=HYPERLINK(\"http://x\")", row["URL"])
	assert.Equal(t, "'-1+1", row["Notes"])
	assert.Equal(t, "'=K", row["Customer Number"])
	assert.Equal(t, "V-1", row["Contract Number"])
	assert.Equal(t, "5.00", row["Cost"])
	assert.Equal(t, "'=X", row["Currency"])
	assert.Equal(t, "2030-01-01", row["Renewal Date"])
}
