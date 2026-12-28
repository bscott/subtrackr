package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits for the price components of a subscription.
const (
	MaxPriceComponents           = 20
	MaxPriceComponentLabelLength = 100
	MaxPriceComponentUnitLength  = 30
)

// PriceComponent is one part of a metered price, such as the unit price of an
// electricity contract. It is information only: Cost stays the amount that is
// paid and the only value totals and statistics use.
type PriceComponent struct {
	Label     string  `json:"label"`
	Amount    float64 `json:"amount"`               // In the subscription's currency, per Unit
	Unit      string  `json:"unit"`                 // What Amount is charged for, e.g. kWh, m³, month or year
	ValidFrom string  `json:"valid_from,omitempty"` // YYYY-MM-DD; empty when no date is recorded
}

// PriceComponents is stored as JSON in one text column, NULL when empty.
type PriceComponents []PriceComponent

// GormDataType makes GORM create a text column.
func (PriceComponents) GormDataType() string { return "text" }

// Value implements driver.Valuer.
func (p PriceComponents) Value() (driver.Value, error) {
	if len(p) == 0 {
		return nil, nil
	}
	data, err := json.Marshal([]PriceComponent(p))
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

// Scan implements sql.Scanner.
func (p *PriceComponents) Scan(value any) error {
	var data []byte
	switch v := value.(type) {
	case nil:
	case string:
		data = []byte(v)
	case []byte:
		data = v
	default:
		return fmt.Errorf("price components: unsupported column type %T", value)
	}
	*p = nil
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, (*[]PriceComponent)(p))
}

// MarshalJSON writes an empty list as [] rather than null.
func (p PriceComponents) MarshalJSON() ([]byte, error) {
	if p == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]PriceComponent(p))
}

// JSON returns the list as the subscription form posts it back.
func (p PriceComponents) JSON() (string, error) {
	data, err := json.Marshal(p)
	return string(data), err
}

// Normalize trims the components, reduces valid_from to its calendar date and
// returns an error that names the first component that is not acceptable.
func (p PriceComponents) Normalize() (PriceComponents, error) {
	if len(p) > MaxPriceComponents {
		return nil, fmt.Errorf("a subscription can have at most %d price components", MaxPriceComponents)
	}
	var result PriceComponents
	for i, component := range p {
		normalized, err := component.normalize()
		if err != nil {
			return nil, fmt.Errorf("price component %d: %w", i+1, err)
		}
		result = append(result, normalized)
	}
	return result, nil
}

// NormalizeRestored holds a backup to the same limits without refusing it: text
// that is too long is cut and a component that is still not acceptable is left out.
func (p PriceComponents) NormalizeRestored() PriceComponents {
	var result PriceComponents
	for _, component := range p {
		if len(result) == MaxPriceComponents {
			break
		}
		component.Label = truncateRunes(strings.TrimSpace(component.Label), MaxPriceComponentLabelLength)
		component.Unit = truncateRunes(strings.TrimSpace(component.Unit), MaxPriceComponentUnitLength)
		if normalized, err := component.normalize(); err == nil {
			result = append(result, normalized)
		}
	}
	return result
}

func (c PriceComponent) normalize() (PriceComponent, error) {
	c.Label = strings.TrimSpace(c.Label)
	c.Unit = strings.TrimSpace(c.Unit)
	switch {
	case c.Label == "":
		return c, errors.New("label is required")
	case utf8.RuneCountInString(c.Label) > MaxPriceComponentLabelLength:
		return c, fmt.Errorf("label must be at most %d characters", MaxPriceComponentLabelLength)
	case c.Unit == "":
		return c, errors.New("unit is required")
	case utf8.RuneCountInString(c.Unit) > MaxPriceComponentUnitLength:
		return c, fmt.Errorf("unit must be at most %d characters", MaxPriceComponentUnitLength)
	case math.IsNaN(c.Amount) || math.IsInf(c.Amount, 0):
		return c, errors.New("amount must be a number")
	case c.Amount < 0:
		return c, errors.New("amount must not be negative")
	}
	if c.ValidFrom = strings.TrimSpace(c.ValidFrom); c.ValidFrom != "" {
		date, err := time.Parse("2006-01-02", c.ValidFrom)
		if err != nil {
			if date, err = time.Parse(time.RFC3339Nano, c.ValidFrom); err != nil {
				return c, errors.New("valid_from must be a date (YYYY-MM-DD)")
			}
		}
		c.ValidFrom = date.Format("2006-01-02")
	}
	return c, nil
}

// AmountText is the amount without rounding or trailing zeros, e.g. 0.243.
func (c PriceComponent) AmountText() string {
	return strconv.FormatFloat(c.Amount, 'f', -1, 64)
}

// Text describes all components on one line for the CSV export, for example
// "Base fee: 101.28 EUR/year; Unit price: 0.243 EUR/kWh from 2027-01-01".
func (p PriceComponents) Text(currency string) string {
	parts := make([]string, len(p))
	for i, c := range p {
		parts[i] = fmt.Sprintf("%s: %s %s/%s", c.Label, c.AmountText(), currency, c.Unit)
		if c.ValidFrom != "" {
			parts[i] += " from " + c.ValidFrom
		}
	}
	return strings.Join(parts, "; ")
}

func truncateRunes(s string, limit int) string {
	if runes := []rune(s); len(runes) > limit {
		return string(runes[:limit])
	}
	return s
}
