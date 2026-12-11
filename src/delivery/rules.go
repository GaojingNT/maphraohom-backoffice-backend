// Package delivery holds the delivery round rules: when an approved bill
// ships, from the cutoff time of its channel and the days with no shipping.
package delivery

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Bangkok is the shop's time zone: cutoffs and "today" are always read in it,
// whatever the server's own zone.
var Bangkok = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Bangkok"); err == nil {
		return loc
	}
	return time.FixedZone("ICT", 7*60*60)
}()

// Why a proposed ship date is what it is.
const (
	ReasonInTime    = "in_time"      // approved by the cutoff: ships that day
	ReasonLate      = "after_cutoff" // approved after the cutoff
	ReasonClosedDay = "closed_day"   // approved on a day with no shipping
)

// Settings are the delivery round rules in effect.
type Settings struct {
	SupplierCutoff string // "HH:MM"
	StockCutoff    string
	ClosedWeekdays []int           // 0 = Sunday
	Holidays       map[string]bool // "YYYY-MM-DD"
}

// DefaultSettings apply until an admin saves any: 15:00, closed on Sundays.
func DefaultSettings() Settings {
	return Settings{SupplierCutoff: "15:00", StockCutoff: "15:00", ClosedWeekdays: []int{0}, Holidays: map[string]bool{}}
}

// Load reads the settings in effect.
func Load(db *gorm.DB) (Settings, error) {
	s := DefaultSettings()
	var rows []models.DeliverySettings
	if err := db.Where("id = 1").Limit(1).Find(&rows).Error; err != nil {
		return s, err
	}
	if len(rows) > 0 {
		s.SupplierCutoff, s.StockCutoff = rows[0].SupplierCutoff, rows[0].StockCutoff
		s.ClosedWeekdays = ParseWeekdays(rows[0].ClosedWeekdays)
	}
	var holidays []models.DeliveryHoliday
	if err := db.Order("day").Find(&holidays).Error; err != nil {
		return s, err
	}
	for _, h := range holidays {
		s.Holidays[h.Day.Format(time.DateOnly)] = true
	}
	return s, nil
}

// ParseWeekdays reads a stored "0,6" list.
func ParseWeekdays(v string) []int {
	out := []int{}
	for _, p := range strings.Split(v, ",") {
		if n, err := strconv.Atoi(p); err == nil && n >= 0 && n <= 6 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// FormatWeekdays is the reverse of ParseWeekdays, sorted.
func FormatWeekdays(days []int) string {
	days = slices.Clone(days)
	slices.Sort(days)
	parts := make([]string, 0, len(days))
	for _, d := range slices.Compact(days) {
		parts = append(parts, strconv.Itoa(d))
	}
	return strings.Join(parts, ",")
}

// ValidCutoff reports whether v is a time "HH:MM".
func ValidCutoff(v string) bool {
	t, err := time.Parse("15:04", v)
	return err == nil && t.Format("15:04") == v
}

// ParseDay reads a "YYYY-MM-DD" as midnight in Bangkok.
func ParseDay(v string) (time.Time, bool) {
	t, err := time.ParseInLocation(time.DateOnly, v, Bangkok)
	return t, err == nil && t.Format(time.DateOnly) == v
}

// Today is now's calendar day in Bangkok, at midnight.
func Today(now time.Time) time.Time {
	y, m, d := now.In(Bangkok).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, Bangkok)
}

// IsClosed reports whether nothing ships on day.
func (s Settings) IsClosed(day time.Time) bool {
	return slices.Contains(s.ClosedWeekdays, int(day.Weekday())) || s.Holidays[day.Format(time.DateOnly)]
}

// maxSkip bounds the search for an open day (settings allow at most six
// closed weekdays, so only a year of holidays could reach it).
const maxSkip = 366

// NextOpen is the first day from day on that ships.
func (s Settings) NextOpen(day time.Time) time.Time {
	for i := 0; i < maxSkip && s.IsClosed(day); i++ {
		day = day.AddDate(0, 0, 1)
	}
	return day
}

// Cutoff is a channel's cutoff time (models.FulfillmentStock / Supplier).
func (s Settings) Cutoff(channel string) string {
	if channel == models.FulfillmentStock {
		return s.StockCutoff
	}
	return s.SupplierCutoff
}

// ShipDate is the day a bill approved at `at` ships on a channel, and why:
// the same day when approved at or before the cutoff, else the next — then
// skipping closed days. The cutoff minute itself is still in time. Binding
// for a supplier; a proposal the admin may change for stock.
func (s Settings) ShipDate(at time.Time, channel string) (time.Time, string) {
	day := Today(at)
	if s.IsClosed(day) {
		return s.NextOpen(day), ReasonClosedDay
	}
	if at.In(Bangkok).Format("15:04") > s.Cutoff(channel) {
		return s.NextOpen(day.AddDate(0, 0, 1)), ReasonLate
	}
	return day, ReasonInTime
}
