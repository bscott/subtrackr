package handlers

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"subtrackr/internal/database"
	"subtrackr/internal/middleware"
	"subtrackr/internal/models"
	"subtrackr/internal/repository"
	"subtrackr/internal/service"
)

// newContractDetailsHandler builds a handler on a fresh database, and a router
// that serves the web form routes and the JSON API routes the way main does.
func newContractDetailsHandler(t *testing.T) (*SubscriptionHandler, *gin.Engine, *service.SubscriptionService) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := database.Initialize(filepath.Join(t.TempDir(), "contract.db"))
	require.NoError(t, err)
	require.NoError(t, database.RunMigrations(db))
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })

	categoryService := service.NewCategoryService(repository.NewCategoryRepository(db))
	subscriptions := service.NewSubscriptionService(repository.NewSubscriptionRepository(db), categoryService)
	settingsRepo := repository.NewSettingsRepository(db)
	handler := NewSubscriptionHandler(
		subscriptions,
		service.NewSettingsService(settingsRepo),
		service.NewCurrencyService(repository.NewExchangeRateRepository(db), settingsRepo),
		nil, nil, categoryService, nil, nil,
	)
	router := gin.New()
	router.POST("/api/subscriptions", handler.CreateSubscription)
	router.PUT("/api/subscriptions/:id", handler.UpdateSubscription)
	router.GET("/api/export/csv", handler.ExportCSV)
	router.GET("/api/backup", handler.BackupData)
	router.POST("/api/restore", handler.RestoreData)
	router.POST("/api/subscriptions/:id/duplicate", handler.DuplicateSubscription)
	v1 := router.Group("/api/v1")
	v1.POST("/subscriptions", middleware.JSONBodyAsForm(), handler.CreateSubscription)
	v1.PUT("/subscriptions/:id", middleware.JSONBodyAsForm(), handler.UpdateSubscription)
	return handler, router, subscriptions
}

func sendJSON(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func dateOnly(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestCreateSubscription_ReferenceNumbersAndMinimumTerm(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	created := createViaForm(t, router, "customer_number=+K-123+&contract_number=V-9&start_date=2026-01-01&minimum_term_end=2028-01-01")
	assert.Equal(t, "K-123", created.CustomerNumber, "surrounding whitespace is trimmed")
	assert.Equal(t, "V-9", created.ContractNumber)

	stored, err := subs.GetByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "K-123", stored.CustomerNumber)
	assert.Equal(t, "V-9", stored.ContractNumber)
	require.NotNil(t, stored.MinimumTermEnd)
	assert.Equal(t, "2028-01-01", stored.MinimumTermEnd.Format("2006-01-02"))

	plain := createViaForm(t, router, "")
	assert.Empty(t, plain.CustomerNumber)
	assert.Empty(t, plain.ContractNumber)
	assert.Nil(t, plain.MinimumTermEnd, "all three stay empty by default")
}

func TestUpdateSubscription_ReferenceNumbers(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	created := createViaForm(t, router, "customer_number=K-1&contract_number=V-1")
	path := "/api/subscriptions/" + strconv.Itoa(int(created.ID))

	require.Equal(t, http.StatusOK, postForm(router, http.MethodPut, path, "notes=unrelated").Code)
	stored, err := subs.GetByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "K-1", stored.CustomerNumber, "absent fields keep their values")
	assert.Equal(t, "V-1", stored.ContractNumber)

	require.Equal(t, http.StatusOK, postForm(router, http.MethodPut, path, "customer_number=K-2&contract_number=").Code)
	stored, err = subs.GetByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "K-2", stored.CustomerNumber)
	assert.Empty(t, stored.ContractNumber, "an empty value clears it")

	exactly := strings.Repeat("ü", models.MaxReferenceNumberLength)
	require.Equal(t, http.StatusOK, postForm(router, http.MethodPut, path, "contract_number="+exactly).Code, "the limit counts characters, not bytes")

	tooLong := strings.Repeat("9", models.MaxReferenceNumberLength+1)
	for _, field := range []string{"customer_number", "contract_number"} {
		rec := postForm(router, http.MethodPut, path, field+"="+tooLong)
		assert.Equal(t, http.StatusBadRequest, rec.Code, field)
		assert.Contains(t, rec.Body.String(), "at most 100 characters", field)
		rec = postForm(router, http.MethodPost, "/api/subscriptions", "name=S&cost=5&schedule=Monthly&status=Active&"+field+"="+tooLong)
		assert.Equal(t, http.StatusBadRequest, rec.Code, field)
	}
	stored, err = subs.GetByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, "K-2", stored.CustomerNumber, "a rejected update changes nothing")
	assert.Equal(t, exactly, stored.ContractNumber)
}

func TestMinimumTermEnd_Validation(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)

	rec := postForm(router, http.MethodPost, "/api/subscriptions", "name=S&cost=5&schedule=Monthly&status=Active&minimum_term_end=someday")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "Minimum term end must be a date")

	rec = postForm(router, http.MethodPost, "/api/subscriptions", "name=S&cost=5&schedule=Monthly&status=Active&start_date=2026-01-01&minimum_term_end=2026-01-01")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "after the start date")

	all, err := subs.GetAll()
	require.NoError(t, err)
	assert.Empty(t, all, "rejected creates store nothing")

	created := createViaForm(t, router, "start_date=2026-01-01&minimum_term_end=2028-01-01")
	path := "/api/subscriptions/" + strconv.Itoa(int(created.ID))
	rec = postForm(router, http.MethodPut, path, "start_date=2028-06-01")
	assert.Equal(t, http.StatusBadRequest, rec.Code, "moving the start past the term end is rejected too")

	require.Equal(t, http.StatusOK, postForm(router, http.MethodPut, path, "minimum_term_end=").Code)
	stored, err := subs.GetByID(created.ID)
	require.NoError(t, err)
	assert.Nil(t, stored.MinimumTermEnd, "an empty value clears it")
}

// A restored subscription may carry a term the form would not accept; edits to
// other fields must still go through.
func TestMinimumTermEnd_UnrelatedEditOfOddTermIsAllowed(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	start, term := dateOnly("2026-06-01"), dateOnly("2026-01-01")
	created, err := subs.Create(&models.Subscription{Name: "Odd", Cost: 1, Schedule: "Monthly", Status: "Active", StartDate: &start, MinimumTermEnd: &term})
	require.NoError(t, err)
	path := "/api/subscriptions/" + strconv.Itoa(int(created.ID))
	rec := postForm(router, http.MethodPut, path, "notes=still+editable")
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	// The edit form posts both dates unchanged along with everything else.
	rec = postForm(router, http.MethodPut, path, "notes=form&start_date=2026-06-01&minimum_term_end=2026-01-01")
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	rec = postForm(router, http.MethodPut, path, "minimum_term_end=2026-02-01")
	assert.Equal(t, http.StatusBadRequest, rec.Code, "changing it to another odd date is still refused")
}

func TestJSONAPI_ContractDetails(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	rec := sendJSON(router, http.MethodPost, "/api/v1/subscriptions",
		`{"name":"Mobile","cost":20,"schedule":"Monthly","status":"Active","customer_number":"C-7","contract_number":"P-8","minimum_term_end":"2028-01-01T00:00:00Z","cancellation_notice_days":30}`)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var created map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	assert.Equal(t, "C-7", created["customer_number"])
	assert.Equal(t, "P-8", created["contract_number"])
	assert.Equal(t, "2028-01-01T00:00:00Z", created["minimum_term_end"], "a GET timestamp is accepted and keeps its date")

	id := strconv.Itoa(int(created["id"].(float64)))
	rec = sendJSON(router, http.MethodPut, "/api/v1/subscriptions/"+id, `{"customer_number":null,"minimum_term_end":null,"contract_number":""}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	stored, err := subs.GetByID(uint(created["id"].(float64)))
	require.NoError(t, err)
	assert.Equal(t, "C-7", stored.CustomerNumber, "null leaves a field unchanged")
	assert.NotNil(t, stored.MinimumTermEnd, "null leaves a field unchanged")
	assert.Empty(t, stored.ContractNumber, "an empty string clears it")

	rec = sendJSON(router, http.MethodPut, "/api/v1/subscriptions/"+id, `{"minimum_term_end":""}`)
	require.Equal(t, http.StatusOK, rec.Code)
	stored, err = subs.GetByID(stored.ID)
	require.NoError(t, err)
	assert.Nil(t, stored.MinimumTermEnd)
}

func TestDuplicateSubscription_StartsWithoutContractNumber(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	created := createViaForm(t, router, "customer_number=K-1&contract_number=V-1&start_date=2026-01-01&minimum_term_end=2028-01-01")
	rec := postForm(router, http.MethodPost, "/api/subscriptions/"+strconv.Itoa(int(created.ID))+"/duplicate", "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var dup models.Subscription
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dup))
	stored, err := subs.GetByID(dup.ID)
	require.NoError(t, err)
	assert.Equal(t, "K-1", stored.CustomerNumber, "the customer number usually covers every contract")
	assert.Empty(t, stored.ContractNumber, "a contract number names one contract")
	assert.NotNil(t, stored.MinimumTermEnd)
}

// Only the price components (#185) were added after them.
func TestExportCSV_ContractDetailColumnsAreTrailing(t *testing.T) {
	_, router, _ := newContractDetailsHandler(t)
	createViaForm(t, router, "customer_number=K-1&contract_number=V-1&start_date=2026-01-01&minimum_term_end=2028-01-01")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/export/csv", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	records, err := csv.NewReader(rec.Body).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 2)
	header := records[0]
	assert.Equal(t, []string{"Customer Number", "Contract Number", "Minimum Term End"}, header[len(header)-4:len(header)-1])
	assert.Equal(t, []string{"K-1", "V-1", "2028-01-01"}, records[1][len(records[1])-4:len(records[1])-1])
}

func TestBackupRestore_KeepsContractDetails(t *testing.T) {
	_, router, subs := newContractDetailsHandler(t)
	createViaForm(t, router, "customer_number=K-1&contract_number=V-1&start_date=2026-01-01&minimum_term_end=2028-01-01")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	backup := bytes.Clone(rec.Body.Bytes())

	// A hand-edited backup is held to the form's limits.
	backup = bytes.Replace(backup, []byte(`"customer_number":"K-1"`), []byte(`"customer_number":"  K-1`+strings.Repeat("x", 150)+`"`), 1)

	restored := restoreBackup(t, router, backup)
	require.Equal(t, http.StatusOK, restored.Code, restored.Body.String())
	all, err := subs.GetAll()
	require.NoError(t, err)
	require.Len(t, all, 1, "replace mode leaves only the restored copy")
	assert.Equal(t, "K-1"+strings.Repeat("x", models.MaxReferenceNumberLength-3), all[0].CustomerNumber)
	assert.Equal(t, "V-1", all[0].ContractNumber)
	require.NotNil(t, all[0].MinimumTermEnd)
	assert.Equal(t, "2028-01-01", all[0].MinimumTermEnd.Format("2006-01-02"))
}

// While the term runs, the iCal cancel-by event sits at the term deadline and
// says so, instead of following the next monthly renewal.
func TestICal_CancelByFollowsMinimumTerm(t *testing.T) {
	handler, _, subs := newContractDetailsHandler(t)
	renewal := time.Now().UTC().AddDate(0, 0, 10).Truncate(24 * time.Hour)
	term := renewal.AddDate(1, 0, 0)
	_, err := subs.Create(&models.Subscription{Name: "Gym", Cost: 30, Schedule: "Monthly", Status: "Active",
		RenewalDate: &renewal, MinimumTermEnd: &term, CancellationNoticeDays: 30})
	require.NoError(t, err)

	ical, err := handler.generateICalContent(false)
	require.NoError(t, err)
	event := findICalEvent(t, ical, "UID:subtrackr-cancelby-")
	assert.Contains(t, event, "DTSTART;VALUE=DATE:"+term.AddDate(0, 0, -30).Format("20060102"))
	assert.Contains(t, event, "before its minimum term ends on "+term.Format("2006-01-02"))
}
