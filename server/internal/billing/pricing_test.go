package billing

import "testing"

func TestFormatMinorAndNormalize(t *testing.T) {
	cases := map[int64]string{150000: "₦1,500", 1200000: "₦12,000", 99: "₦0.99", 123456789: "₦1,234,567.89"}
	for minor, want := range cases {
		if got := FormatMinor("NGN", minor); got != want {
			t.Errorf("FormatMinor(%d) = %q, want %q", minor, got, want)
		}
	}
	p := Plan{ID: " Monthly ", Name: "M", Interval: "Month", Prices: map[string]Amount{"usd": {Minor: 499}}}
	p.Normalize()
	if p.ID != "monthly" || p.Interval != "month" || p.Prices["USD"].Display != "$4.99" || p.Prices["USD"].Currency != "USD" {
		t.Fatalf("normalize = %+v", p)
	}
}
