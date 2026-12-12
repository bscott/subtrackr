package apidocs

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"subtrackr/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type document struct {
	Components struct {
		Schemas map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"schemas"`
	} `json:"components"`
}

func jsonFields(model any) []string {
	t := reflect.TypeOf(model)
	fields := make([]string, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		name := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
		if name != "" && name != "-" {
			fields = append(fields, name)
		}
	}
	sort.Strings(fields)
	return fields
}

// The documented response schemas must list exactly the fields the models
// serialize, so adding or renaming a JSON field fails here until the spec follows.
func TestResponseSchemasMatchModels(t *testing.T) {
	var doc document
	require.NoError(t, json.Unmarshal(Spec(), &doc))

	for name, model := range map[string]any{
		"Subscription":   models.Subscription{},
		"Category":       models.Category{},
		"Tag":            models.Tag{},
		"Stats":          models.Stats{},
		"CurrencyTotals": models.CurrencyTotals{},
	} {
		schema, ok := doc.Components.Schemas[name]
		require.True(t, ok, "schema %s is missing", name)
		documented := make([]string, 0, len(schema.Properties))
		for field := range schema.Properties {
			documented = append(documented, field)
		}
		sort.Strings(documented)
		assert.Equal(t, jsonFields(model), documented, "schema %s", name)
	}
}

func TestHandlerServesSpec(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET(Path, Handler)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, Path, nil))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "application/json; charset=utf-8", recorder.Header().Get("Content-Type"))
	var body map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	assert.Equal(t, "3.0.3", body["openapi"])
}

// A subscription fetched with GET can be sent back with PUT unchanged, so the
// input schema must accept the shapes GET returns: tags as a list of tag
// objects and dates as RFC 3339 timestamps.
func TestSubscriptionInputAcceptsGetShapes(t *testing.T) {
	var doc document
	require.NoError(t, json.Unmarshal(Spec(), &doc))
	input, ok := doc.Components.Schemas["SubscriptionInput"]
	require.True(t, ok, "schema SubscriptionInput is missing")

	var tags struct {
		AnyOf []struct {
			Type  string `json:"type"`
			Items struct {
				Type string `json:"type"`
			} `json:"items"`
		} `json:"anyOf"`
	}
	require.NoError(t, json.Unmarshal(input.Properties["tags"], &tags))
	shapes := []string{}
	for _, s := range tags.AnyOf {
		shapes = append(shapes, s.Type+":"+s.Items.Type)
	}
	assert.ElementsMatch(t, []string{"string:", "array:string", "array:object"}, shapes)

	for _, field := range []string{"start_date", "renewal_date", "cancellation_date", "minimum_term_end"} {
		var date struct {
			AnyOf []struct {
				Format string `json:"format"`
			} `json:"anyOf"`
		}
		require.NoError(t, json.Unmarshal(input.Properties[field], &date), field)
		formats := []string{}
		for _, s := range date.AnyOf {
			formats = append(formats, s.Format)
		}
		assert.ElementsMatch(t, []string{"date", "date-time"}, formats, field)
	}
}

// Every field a client can set must be documented as input. The Subscription
// fields left out here are maintained by the server; the extra input fields are
// accepted without being stored under that name.
func TestSubscriptionInputCoversWritableFields(t *testing.T) {
	var doc document
	require.NoError(t, json.Unmarshal(Spec(), &doc))
	input, ok := doc.Components.Schemas["SubscriptionInput"]
	require.True(t, ok, "schema SubscriptionInput is missing")

	serverManaged := map[string]bool{
		"id": true, "category": true, "created_at": true, "updated_at": true,
		"date_calculation_version": true,
		"last_reminder_sent":       true, "last_reminder_renewal_date": true, "last_reminder_window": true,
		"last_cancellation_reminder_sent": true, "last_cancellation_reminder_date": true, "last_cancellation_reminder_window": true,
		"last_to_cancel_reminder_sent": true, "last_to_cancel_reminder_anchor": true,
	}
	inputOnly := map[string]bool{"autopay_known": true}

	writable := []string{}
	for _, field := range jsonFields(models.Subscription{}) {
		if !serverManaged[field] {
			writable = append(writable, field)
		}
	}
	documented := []string{}
	for field := range input.Properties {
		if !inputOnly[field] {
			documented = append(documented, field)
		}
	}
	sort.Strings(documented)
	assert.Equal(t, writable, documented)
}
