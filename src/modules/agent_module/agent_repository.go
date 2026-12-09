package agent_module

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"maphraohom.app/maphraohom-backoffice/internal/encryption"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Repository holds the agent module's queries.
type Repository struct {
	db *gorm.DB
}

// errStoreNotFound marks a storeId that doesn't exist (→ 400 on storeId).
var errStoreNotFound = errors.New("store not found")

// agentRoleID returns the agent role's id (seeded on startup).
func (r Repository) agentRoleID(tx *gorm.DB) (int, error) {
	var role models.Role
	if err := tx.Where("name = ?", models.RoleAgent).First(&role).Error; err != nil {
		return 0, err
	}
	return role.ID, nil
}

// agentsQuery selects users whose role is agent.
func (r Repository) agentsQuery(tx *gorm.DB) *gorm.DB {
	return tx.Model(&models.User{}).
		Joins("JOIN tbl_roles ON tbl_roles.id = tbl_users.role_id AND tbl_roles.deleted_at IS NULL").
		Where("tbl_roles.name = ?", models.RoleAgent)
}

// ListAgents returns every agent (active or not) with their store, by name.
func (r Repository) ListAgents() ([]models.User, error) {
	agents := make([]models.User, 0)
	err := r.agentsQuery(r.db).
		Preload("Stores").
		Preload("CreatedByUser", nameOnly).
		Order("tbl_users.first_name, tbl_users.last_name, tbl_users.id").
		Find(&agents).Error
	return agents, err
}

// GetAgent returns one agent; a user who isn't an agent is
// ErrRecordNotFound.
func (r Repository) GetAgent(id int) (models.User, error) {
	var agent models.User
	err := r.agentsQuery(r.db).Preload("Stores").Preload("CreatedByUser", nameOnly).Where("tbl_users.id = ?", id).First(&agent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return agent, exception.ErrRecordNotFound
	}
	return agent, err
}

// emailTaken reports whether another user (soft-deleted ones included —
// the email column is unique across them) already uses email.
func emailTaken(tx *gorm.DB, email string, exceptID int) (bool, error) {
	var count int64
	err := tx.Unscoped().Model(&models.User{}).Where("lower(email) = lower(?) AND id <> ?", email, exceptID).Count(&count).Error
	return count > 0, err
}

func storeExists(tx *gorm.DB, id int) (bool, error) {
	var count int64
	err := tx.Model(&models.Store{}).Where("id = ?", id).Count(&count).Error
	return count > 0, err
}

// setAgentStore makes storeID the agent's one and only store.
func setAgentStore(tx *gorm.DB, userID int, storeID int) error {
	if err := tx.Where("user_id = ?", userID).Delete(&models.UserStore{}).Error; err != nil {
		return err
	}
	return tx.Create(&models.UserStore{UserID: userID, StoreID: storeID}).Error
}

// CreateAgent creates an active user with the agent role, bound to one
// store.
func (r Repository) CreateAgent(dto CreateAgent, createdBy int) (models.User, error) {
	var agent models.User
	err := r.db.Transaction(func(tx *gorm.DB) error {
		taken, err := emailTaken(tx, dto.Email, 0)
		if err != nil {
			return err
		}
		if taken {
			return exception.ErrEmailAlreadyTaken
		}
		ok, err := storeExists(tx, dto.StoreID)
		if err != nil {
			return err
		}
		if !ok {
			return errStoreNotFound
		}
		roleID, err := r.agentRoleID(tx)
		if err != nil {
			return err
		}

		agent = models.User{
			Email:     dto.Email,
			FirstName: dto.FirstName,
			LastName:  dto.LastName,
			Password:  encryption.EncryptPassword(dto.Password, ""),
			RoleID:    &roleID,
			IsActive:  true,
			Phone:     strings.TrimSpace(dto.Phone),
			Address:   strings.TrimSpace(dto.Address),
			// Only digits are stored; the caller already validated it.
			NationalID:  models.NormalizeNationalID(dto.NationalID),
			CreatedByID: &createdBy,
		}
		if err := tx.Omit("Role", "Stores", "CreatedByUser").Create(&agent).Error; err != nil {
			return err
		}
		return setAgentStore(tx, agent.ID, dto.StoreID)
	})
	if err != nil {
		return agent, err
	}
	return r.GetAgent(agent.ID)
}

// UpdateAgent edits an agent's name, email, store and active flag.
func (r Repository) UpdateAgent(id int, dto UpdateAgent) (models.User, error) {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if _, err := r.GetAgent(id); err != nil {
			return err
		}
		taken, err := emailTaken(tx, dto.Email, id)
		if err != nil {
			return err
		}
		if taken {
			return exception.ErrEmailAlreadyTaken
		}
		ok, err := storeExists(tx, dto.StoreID)
		if err != nil {
			return err
		}
		if !ok {
			return errStoreNotFound
		}
		if err := tx.Model(&models.User{}).Where("id = ?", id).Updates(map[string]any{
			"email":       dto.Email,
			"first_name":  dto.FirstName,
			"last_name":   dto.LastName,
			"is_active":   *dto.IsActive,
			"phone":       strings.TrimSpace(dto.Phone),
			"address":     strings.TrimSpace(dto.Address),
			"national_id": models.NormalizeNationalID(dto.NationalID),
		}).Error; err != nil {
			return err
		}
		return setAgentStore(tx, id, dto.StoreID)
	})
	if err != nil {
		return models.User{}, err
	}
	return r.GetAgent(id)
}

// ResetAgentPassword sets a new password for an agent.
func (r Repository) ResetAgentPassword(id int, password string) error {
	if _, err := r.GetAgent(id); err != nil {
		return err
	}
	return r.db.Model(&models.User{}).Where("id = ?", id).Update("password", encryption.EncryptPassword(password, "")).Error
}

// TargetsFor returns each agent's target (kg) for period, keyed by agent
// id. Rows without a kg target (from when targets were in baht) are left
// out — they count as "no target".
func (r Repository) TargetsFor(period string) (map[int]decimal.Decimal, error) {
	rows := make([]models.AgentTarget, 0)
	if err := r.db.Where("period = ? AND target_kg IS NOT NULL", period).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[int]decimal.Decimal, len(rows))
	for _, row := range rows {
		out[row.UserID] = *row.TargetKg
	}
	return out, nil
}

// SetTarget creates or replaces an agent's target (kg) for period.
func (r Repository) SetTarget(agentID int, period string, kg decimal.Decimal, by int) error {
	if _, err := r.GetAgent(agentID); err != nil {
		return err
	}
	row := models.AgentTarget{UserID: agentID, Period: period, TargetKg: &kg, CreatedBy: &by, UpdatedBy: &by}
	return r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}, {Name: "period"}},
		DoUpdates: clause.Assignments(map[string]any{
			"target_kg":  kg,
			"updated_by": by,
			"updated_at": gorm.Expr("now()"),
		}),
	}).Omit("User").Create(&row).Error
}

// CopyPreviousTargets gives every agent without a target for period the one
// they had the month before. Agents that already have one are left as is
// (a baht-era row without a kg target is filled in). Returns how many
// targets were created or filled in.
func (r Repository) CopyPreviousTargets(period string, previous string, by int) (int64, error) {
	res := r.db.Exec(`
		INSERT INTO tbl_agent_targets (user_id, period, target_kg, created_by, updated_by, created_at, updated_at)
		SELECT prev.user_id, ?, prev.target_kg, ?, ?, now(), now()
		FROM tbl_agent_targets prev
		WHERE prev.period = ? AND prev.target_kg IS NOT NULL
		ON CONFLICT (user_id, period) DO UPDATE
			SET target_kg = EXCLUDED.target_kg, updated_by = EXCLUDED.updated_by, updated_at = now()
			WHERE tbl_agent_targets.target_kg IS NULL
	`, period, by, by, previous)
	return res.RowsAffected, res.Error
}

// salesRow is one agent's sales for a month.
type salesRow struct {
	AgentID     int
	MeatKg      decimal.Decimal
	MeatAmount  decimal.Decimal
	WaterLiters decimal.Decimal
	WaterAmount decimal.Decimal
	OtherAmount decimal.Decimal
	BillCount   int
}

// SalesFor totals each agent's live, approved receipt bills created in [from, to) by
// report group. agentIDs limits it to those users. Uses the report group
// and litres snapshotted onto bill_items when billed, so reclassifying a
// product or changing a bottle size never changes past months.
//
// Kilograms are the quantity of coconut-meat items billed in กก. (the dot
// is ignored — one product was saved as "กก"); litres are bottles × litres
// per bottle.
func (r Repository) SalesFor(from time.Time, to time.Time, agentIDs []int) (map[int]salesRow, error) {
	out := make(map[int]salesRow)
	if len(agentIDs) == 0 {
		return out, nil
	}
	rows := make([]salesRow, 0)
	err := r.db.Raw(fmt.Sprintf(`
		SELECT
			b.created_by AS agent_id,
			COALESCE(SUM(bi.quantity) FILTER (WHERE bi.report_group = '%[1]s' AND replace(bi.unit, '.', '') = 'กก'), 0) AS meat_kg,
			COALESCE(SUM(bi.subtotal) FILTER (WHERE bi.report_group = '%[1]s'), 0) AS meat_amount,
			COALESCE(SUM(bi.quantity * COALESCE(bi.liters_per_unit, 0)) FILTER (WHERE bi.report_group = '%[2]s'), 0) AS water_liters,
			COALESCE(SUM(bi.subtotal) FILTER (WHERE bi.report_group = '%[2]s'), 0) AS water_amount,
			COALESCE(SUM(bi.subtotal) FILTER (WHERE bi.report_group IS NULL OR bi.report_group NOT IN ('%[1]s', '%[2]s')), 0) AS other_amount,
			COUNT(DISTINCT b.id) AS bill_count
		FROM tbl_bills b
		JOIN tbl_bill_items bi ON bi.bill_id = b.id
		WHERE b.deleted_at IS NULL
			AND b.approval_status = 'approved'
			AND b.type = ?
			AND b.created_at >= ? AND b.created_at < ?
			AND b.created_by IN ?
		GROUP BY b.created_by
	`, models.ReportGroupCoconutMeat, models.ReportGroupCoconutWater), models.BillTypeReceipt, from, to, agentIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.AgentID] = row
	}
	return out, nil
}

// nameOnly preloads a user's id and name (unscoped — an agent keeps showing
// who created them after that admin is removed).
func nameOnly(db *gorm.DB) *gorm.DB {
	return db.Unscoped().Select("id", "first_name", "last_name")
}

// GetUser loads a user (for an agent's own dashboard row).
func (r Repository) GetUser(id int) (models.User, error) {
	var user models.User
	err := r.db.First(&user, id).Error
	return user, err
}
