package delivery

import (
	"testing"
	"time"

	"maphraohom.app/maphraohom-backoffice/src/models"
)

func at(v string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", v, Bangkok)
	if err != nil {
		panic(err)
	}
	return t
}

func TestShipDate(t *testing.T) {
	s := DefaultSettings()
	s.Holidays["2026-12-31"], s.Holidays["2027-01-01"] = true, true
	s.StockCutoff = "10:00"
	cases := []struct{ at, channel, want, reason string }{
		{"2026-12-11 14:30:00", models.FulfillmentSupplier, "2026-12-11", ReasonInTime},
		{"2026-12-11 15:00:59", models.FulfillmentSupplier, "2026-12-11", ReasonInTime},
		{"2026-12-11 15:01:00", models.FulfillmentSupplier, "2026-12-12", ReasonLate},
		{"2026-12-12 15:30:00", models.FulfillmentSupplier, "2026-12-14", ReasonLate},
		{"2026-12-13 09:00:00", models.FulfillmentSupplier, "2026-12-14", ReasonClosedDay},
		{"2026-12-13 18:00:00", models.FulfillmentSupplier, "2026-12-14", ReasonClosedDay},
		{"2026-12-30 15:30:00", models.FulfillmentSupplier, "2027-01-02", ReasonLate},
		{"2026-12-11 14:30:00", models.FulfillmentStock, "2026-12-12", ReasonLate},
	}
	for _, c := range cases {
		day, reason := s.ShipDate(at(c.at), c.channel)
		if got := day.Format(time.DateOnly); got != c.want || reason != c.reason {
			t.Errorf("%s %s: got %s %s, want %s %s", c.at, c.channel, got, reason, c.want, c.reason)
		}
	}
}

// The cutoff is read in Bangkok whatever zone the timestamp carries:
// 18:30 UTC on the 11th is 01:30 on the 12th there.
func TestShipDateOtherZone(t *testing.T) {
	day, _ := DefaultSettings().ShipDate(time.Date(2026, 12, 11, 18, 30, 0, 0, time.UTC), models.FulfillmentSupplier)
	if got := day.Format(time.DateOnly); got != "2026-12-12" {
		t.Errorf("got %s", got)
	}
}

func TestWeekdaysRoundTrip(t *testing.T) {
	if got := FormatWeekdays(ParseWeekdays("6,0,0,9,x")); got != "0,6" {
		t.Errorf("got %q", got)
	}
	if got := FormatWeekdays(ParseWeekdays("")); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestValidCutoff(t *testing.T) {
	for v, want := range map[string]bool{"15:00": true, "00:00": true, "9:00": false, "24:00": false, "": false} {
		if ValidCutoff(v) != want {
			t.Errorf("%q: want %v", v, want)
		}
	}
}
