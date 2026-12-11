package delivery_module

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/delivery"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Repository holds the delivery round queries.
type Repository struct {
	db *gorm.DB
}

// tracked is every live, approved bill with a delivery status.
func tracked(db *gorm.DB) *gorm.DB {
	return db.Model(&models.Bill{}).Where("delivery_status IS NOT NULL AND approval_status = ?", models.BillApprovalApproved)
}

func userName(db *gorm.DB) *gorm.DB {
	return db.Unscoped().Select("id", "first_name", "last_name")
}

func preloadRound(db *gorm.DB) *gorm.DB {
	return db.
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Preload("Items.Product", func(db *gorm.DB) *gorm.DB { return db.Unscoped().Select("id", "name") }).
		Preload("FulfillmentSupplier", func(db *gorm.DB) *gorm.DB { return db.Unscoped().Select("id", "name", "shop_branch") }).
		Preload("Creator", userName)
}

// BillsOn lists the bills of a round, in the order they were approved.
func (r Repository) BillsOn(day string) ([]models.Bill, error) {
	var bills []models.Bill
	err := preloadRound(tracked(r.db)).Where("ship_date = ?", day).Order("approved_at, id").Find(&bills).Error
	return bills, err
}

// Overdue lists the bills from rounds before today that still need someone:
// not shipped yet, or failed and without a new date. Oldest first.
func (r Repository) Overdue(today string) ([]models.Bill, error) {
	var bills []models.Bill
	err := preloadRound(tracked(r.db)).
		Where("ship_date < ? AND delivery_status IN ?", today, []string{models.DeliveryWaiting, models.DeliveryFailed}).
		Order("ship_date, approved_at, id").Find(&bills).Error
	return bills, err
}

// CountByDay counts the bills of each round in [from, to].
func (r Repository) CountByDay(from, to string) (map[string]int, error) {
	var rows []struct {
		ShipDate time.Time
		N        int
	}
	err := tracked(r.db).Select("ship_date, COUNT(*) AS n").
		Where("ship_date BETWEEN ? AND ?", from, to).Group("ship_date").Scan(&rows).Error
	out := make(map[string]int, len(rows))
	for _, row := range rows {
		out[row.ShipDate.Format(time.DateOnly)] = row.N
	}
	return out, err
}

// DueCount is how many bills need shipping now: waiting with a ship date of
// today or earlier, or failed in an earlier round.
func (r Repository) DueCount(today string) (int64, error) {
	var n int64
	err := tracked(r.db).
		Where("(delivery_status = ? AND ship_date <= ?) OR (delivery_status = ? AND ship_date < ?)",
			models.DeliveryWaiting, today, models.DeliveryFailed, today).Count(&n).Error
	return n, err
}

// Suppliers lists the customers flagged as suppliers (the channels besides
// the warehouse), by name.
func (r Repository) Suppliers() ([]models.Customer, error) {
	var out []models.Customer
	err := r.db.Select("id", "name", "shop_branch").Where("is_supplier").Order("name, id").Find(&out).Error
	return out, err
}

// change is one step applied to a bill's delivery.
type change struct {
	Action string
	// From are the statuses the bill may be in.
	From []string
	// Status it gets.
	Status string
	// OnlyOn limits the change to bills shipping that day ("" = any).
	OnlyOn string
	// ToDate, when set, is the new ship date.
	ToDate *time.Time
	// Note, when set, replaces the bill's delivery note.
	Note  *string
	Actor int
}

// apply makes the change on every given bill that allows it, under row
// locks, and records it in the history. Returns the ids changed; the others
// are left alone.
func (r Repository) apply(ids []int, ch change) ([]int, error) {
	done := []int{}
	if len(ids) == 0 {
		return done, nil
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var bills []models.Bill
		q := tracked(tx).Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "ship_date").
			Where("id IN ? AND delivery_status IN ?", ids, ch.From).Order("id")
		if ch.OnlyOn != "" {
			q = q.Where("ship_date = ?", ch.OnlyOn)
		}
		if err := q.Find(&bills).Error; err != nil || len(bills) == 0 {
			return err
		}

		now := time.Now()
		updates := map[string]any{"delivery_status": ch.Status, "shipped_at": nil}
		if ch.Status == models.DeliveryShipped {
			updates["shipped_at"] = now
		}
		if ch.ToDate != nil {
			updates["ship_date"] = ch.ToDate
		}
		events := make([]models.BillDeliveryEvent, 0, len(bills))
		for _, b := range bills {
			e := models.BillDeliveryEvent{BillID: b.ID, Action: ch.Action, ToDate: b.ShipDate, ActorID: &ch.Actor}
			if ch.ToDate != nil {
				e.FromDate, e.ToDate = b.ShipDate, ch.ToDate
			}
			if ch.Note != nil {
				e.Note = *ch.Note
			}
			events = append(events, e)
			done = append(done, b.ID)
		}
		if ch.Note != nil {
			updates["delivery_note"] = *ch.Note
		}
		if err := tx.Model(&models.Bill{}).Where("id IN ?", done).Updates(updates).Error; err != nil {
			return err
		}
		return tx.Create(&events).Error
	})
	if err != nil {
		return nil, err
	}
	return done, nil
}

// Bill loads one tracked bill with what the round shows.
func (r Repository) Bill(id int) (models.Bill, error) {
	var bill models.Bill
	err := preloadRound(tracked(r.db)).First(&bill, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return bill, exception.ErrRecordNotFound
	}
	return bill, err
}

// SaveSettings replaces the settings and the holiday list.
func (r Repository) SaveSettings(row models.DeliverySettings, holidays []time.Time) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		row.ID = 1
		row.UpdatedAt = time.Now()
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
			return err
		}
		del := tx.Where("TRUE")
		if len(holidays) > 0 {
			days := make([]string, 0, len(holidays))
			for _, h := range holidays {
				days = append(days, h.Format(time.DateOnly))
			}
			del = tx.Where("day NOT IN ?", days)
		}
		if err := del.Delete(&models.DeliveryHoliday{}).Error; err != nil {
			return err
		}
		if len(holidays) == 0 {
			return nil
		}
		rows := make([]models.DeliveryHoliday, 0, len(holidays))
		for _, h := range holidays {
			rows = append(rows, models.DeliveryHoliday{Day: h})
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
	})
}

// Settings — see delivery.Load.
func (r Repository) Settings() (delivery.Settings, error) { return delivery.Load(r.db) }
