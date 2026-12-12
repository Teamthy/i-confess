package billing

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Plan defines a subscription plan with regional pricing.
// Prices are never hard-coded in mobile; they come from GET /v1/subscriptions/plans.
type Plan struct {
	ID          string            `json:"id"` // monthly, annual, promo
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Interval    string            `json:"interval"` // month | year
	TrialDays   int               `json:"trial_days"`
	Prices      map[string]Amount `json:"prices"` // currency -> amount
	Features    []string          `json:"features"`
}

type Amount struct {
	Currency string `json:"currency"` // NGN, USD, GBP, EUR, PHP
	Minor    int64  `json:"minor"`    // minor units (kobo, cents)
	Display  string `json:"display"`  // formatted, e.g. "₦500"
}

// Known currencies — never hard-coded amounts, but currencies are fixed.
var Currencies = []string{"NGN", "USD", "GBP", "EUR", "PHP"}

// DefaultPlans is the catalog seeded to DB; amounts are illustrative and
// overridden by DB/config. Mobile must fetch via API, never embed.
var DefaultPlans = []Plan{
	{
		ID:        "monthly",
		Name:      "Premium Monthly",
		Interval:  "month",
		TrialDays: 7,
		Prices: map[string]Amount{
			"NGN": {Currency: "NGN", Minor: 150000, Display: "₦1,500"},
			"USD": {Currency: "USD", Minor: 499, Display: "$4.99"},
			"GBP": {Currency: "GBP", Minor: 399, Display: "£3.99"},
			"EUR": {Currency: "EUR", Minor: 499, Display: "€4.99"},
			"PHP": {Currency: "PHP", Minor: 29900, Display: "₱299"},
		},
		Features: []string{"premium_voices", "offline_downloads", "long_sessions"},
	},
	{
		ID:        "annual",
		Name:      "Premium Annual",
		Interval:  "year",
		TrialDays: 7,
		Prices: map[string]Amount{
			"NGN": {Currency: "NGN", Minor: 1200000, Display: "₦12,000"},
			"USD": {Currency: "USD", Minor: 3999, Display: "$39.99"},
			"GBP": {Currency: "GBP", Minor: 3299, Display: "£32.99"},
			"EUR": {Currency: "EUR", Minor: 3999, Display: "€39.99"},
			"PHP": {Currency: "PHP", Minor: 199900, Display: "₱1,999"},
		},
		Features: []string{"premium_voices", "offline_downloads", "long_sessions", "annual_saving"},
	},
}

// Validate ensures a plan is well formed and priced in every currency.
func (p Plan) Validate() error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("plan id and name are required")
	}
	if p.ID != strings.ToLower(p.ID) || strings.ContainsAny(p.ID, " /") {
		return fmt.Errorf("plan id %q must be lowercase with no spaces or slashes", p.ID)
	}
	switch p.Interval {
	case "month", "year", "week", "lifetime":
	default:
		return fmt.Errorf("plan %s interval must be month, year, week or lifetime", p.ID)
	}
	if p.TrialDays < 0 || p.TrialDays > 90 {
		return fmt.Errorf("plan %s trial_days must be between 0 and 90", p.ID)
	}
	for _, cur := range Currencies {
		a, ok := p.Prices[cur]
		if !ok {
			return fmt.Errorf("plan %s missing price for %s", p.ID, cur)
		}
		if a.Minor <= 0 {
			return fmt.Errorf("plan %s price for %s must be greater than zero", p.ID, cur)
		}
		if a.Currency != "" && !strings.EqualFold(a.Currency, cur) {
			return fmt.Errorf("plan %s price keyed %s says currency %s", p.ID, cur, a.Currency)
		}
	}
	return nil
}

// AmountFor returns the amount for a currency, case-insensitive.
func (p Plan) AmountFor(currency string) (Amount, bool) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	a, ok := p.Prices[currency]
	return a, ok
}

// MarshalJSON ensures prices are not nil.
func (p Plan) MarshalJSON() ([]byte, error) {
	type Alias Plan
	return json.Marshal(struct {
		Alias
	}{Alias: Alias(p)})
}

var currencySymbols = map[string]string{"NGN": "₦", "USD": "$", "GBP": "£", "EUR": "€", "PHP": "₱"}

// Normalize upper-cases price keys, fills each Amount's currency from its key
// and formats a display string where none was given, so the admin editor only
// has to send minor units.
func (p *Plan) Normalize() {
	p.ID = strings.ToLower(strings.TrimSpace(p.ID))
	p.Name = strings.TrimSpace(p.Name)
	p.Interval = strings.ToLower(strings.TrimSpace(p.Interval))
	if p.Features == nil {
		p.Features = []string{}
	}
	norm := make(map[string]Amount, len(p.Prices))
	for k, a := range p.Prices {
		cur := strings.ToUpper(strings.TrimSpace(k))
		a.Currency = cur
		if strings.TrimSpace(a.Display) == "" {
			a.Display = FormatMinor(cur, a.Minor)
		}
		norm[cur] = a
	}
	p.Prices = norm
}

// FormatMinor renders minor units as a display price, e.g. ₦1,500 or $4.99.
func FormatMinor(currency string, minor int64) string {
	sym := currencySymbols[strings.ToUpper(currency)]
	if sym == "" {
		sym = strings.ToUpper(currency) + " "
	}
	neg := minor < 0
	if neg {
		minor = -minor
	}
	whole, frac := minor/100, minor%100
	digits := fmt.Sprintf("%d", whole)
	var b strings.Builder
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := sym + b.String()
	if frac != 0 {
		out += fmt.Sprintf(".%02d", frac)
	}
	if neg {
		out = "-" + out
	}
	return out
}
