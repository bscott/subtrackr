package models

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPriceComponentsNormalize(t *testing.T) {
	got, err := PriceComponents{
		{Label: " Base fee ", Amount: 101.28, Unit: " year "},
		{Label: "Unit price", Amount: 0.243, Unit: "kWh", ValidFrom: "2027-01-01T00:00:00Z"},
	}.Normalize()
	require.NoError(t, err)
	assert.Equal(t, PriceComponents{
		{Label: "Base fee", Amount: 101.28, Unit: "year"},
		{Label: "Unit price", Amount: 0.243, Unit: "kWh", ValidFrom: "2027-01-01"},
	}, got)

	for name, c := range map[string]PriceComponent{
		"label is required":           {Label: " ", Unit: "kWh"},
		"label must be at most":       {Label: strings.Repeat("ä", 101), Unit: "kWh"},
		"unit is required":            {Label: "Price"},
		"unit must be at most":        {Label: "Price", Unit: strings.Repeat("³", 31)},
		"amount must not be negative": {Label: "Price", Unit: "kWh", Amount: -1},
		"amount must be a number":     {Label: "Price", Unit: "kWh", Amount: math.Inf(1)},
		"valid_from must be a date":   {Label: "Price", Unit: "kWh", ValidFrom: "01.01.2027"},
	} {
		_, err := PriceComponents{{Label: "ok", Unit: "kWh"}, c}.Normalize()
		assert.ErrorContains(t, err, "price component 2: "+name)
	}
	_, err = make(PriceComponents, MaxPriceComponents+1).Normalize()
	assert.ErrorContains(t, err, "at most 20")
}

func TestPriceComponentsNormalizeRestored(t *testing.T) {
	list := PriceComponents{
		{Label: strings.Repeat("x", 150), Amount: 1, Unit: "kWh"},
		{Label: "negative", Amount: -1, Unit: "kWh"},
		{Label: "no unit", Amount: 1},
	}
	got := list.NormalizeRestored()
	require.Len(t, got, 1)
	assert.Len(t, got[0].Label, MaxPriceComponentLabelLength)

	many := make(PriceComponents, 30)
	for i := range many {
		many[i] = PriceComponent{Label: "Price", Unit: "kWh"}
	}
	assert.Len(t, many.NormalizeRestored(), MaxPriceComponents)
}

func TestPriceComponentsStorageAndText(t *testing.T) {
	list := PriceComponents{{Label: "Fresh water", Amount: 2.4, Unit: "m³"}, {Label: "Unit price", Amount: 0.243, Unit: "kWh", ValidFrom: "2027-01-01"}}
	stored, err := list.Value()
	require.NoError(t, err)
	var read PriceComponents
	require.NoError(t, read.Scan(stored))
	assert.Equal(t, list, read)
	require.NoError(t, read.Scan([]byte(stored.(string))))
	assert.Equal(t, list, read)

	stored, err = PriceComponents{}.Value()
	require.NoError(t, err)
	assert.Nil(t, stored)
	require.NoError(t, read.Scan(nil))
	assert.Empty(t, read)

	data, err := json.Marshal(Subscription{})
	require.NoError(t, err)
	assert.Contains(t, string(data), `"price_components":[]`)
	assert.Equal(t, "Fresh water: 2.4 EUR/m³; Unit price: 0.243 EUR/kWh from 2027-01-01", list.Text("EUR"))
}
