package bill_module

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/responses"
)

// Admin decisions on an agent's bill (POST /bills/:id/{approve,return,reject}).
const (
	DecisionApprove = "approve"
	DecisionReturn  = "return"
	DecisionReject  = "reject"
)

// maxApprovalNote is the longest reason accepted (runes) — the column is
// varchar(500).
const maxApprovalNote = 500

// decisionAllowedFrom reports whether a bill in status may receive this
// decision: return only while pending (the agent has it otherwise);
// approve/reject while pending or returned (the admin may settle a bill that
// was sent back without waiting for the agent).
func decisionAllowedFrom(decision string, status string) bool {
	switch decision {
	case DecisionReturn:
		return status == models.BillApprovalPending
	case DecisionApprove, DecisionReject:
		return status == models.BillApprovalPending || status == models.BillApprovalReturned
	}
	return false
}

// decisionStatus / decisionEvent map a decision to the bill's new status and
// its history action.
func decisionStatus(decision string) string {
	switch decision {
	case DecisionApprove:
		return models.BillApprovalApproved
	case DecisionReturn:
		return models.BillApprovalReturned
	}
	return models.BillApprovalRejected
}

func decisionEvent(decision string) string {
	switch decision {
	case DecisionApprove:
		return models.BillEventApproved
	case DecisionReturn:
		return models.BillEventReturned
	}
	return models.BillEventRejected
}

// validateDecisionNote trims the reason and checks it: required to return or
// reject (the agent must know why), optional to approve; ≤ 500 characters.
func validateDecisionNote(decision string, note string) (string, []exception.ParameterError) {
	note = strings.TrimSpace(note)
	if note == "" && decision != DecisionApprove {
		return note, []exception.ParameterError{{FailedField: "note", Tag: "required", Value: ""}}
	}
	if len([]rune(note)) > maxApprovalNote {
		return note, []exception.ParameterError{{FailedField: "note", Tag: "max=500", Value: ""}}
	}
	return note, nil
}

// addApprovalEvent appends one step to a bill's approval history.
func addApprovalEvent(tx *gorm.DB, billID int, action string, note string, actor *int) error {
	return tx.Create(&models.BillApprovalEvent{BillID: billID, Action: action, Note: note, ActorID: actor}).Error
}

// DecideBillInput is a validated admin decision.
type DecideBillInput struct {
	BillID   int
	Decision string
	Note     string
	ActorID  *int
	// Fulfillment is applied on approve of a receipt bill (already
	// validated by checkFulfillment).
	Fulfillment dtos.Fulfillment
	// ShipDate is the delivery day of an approved receipt bill (see
	// Service.shipDateFor); nil otherwise.
	ShipDate *time.Time
}

// DecideBill applies an admin decision under the bill's row lock: approving
// takes the next book/receipt number of the bill's store and type and sets
// its fulfillment channel; returning/rejecting stores the reason. Every
// decision is added to the history. ErrBillNotPending when the bill's
// status doesn't allow it (e.g. two admins deciding at once).
func (r Repository) DecideBill(ctx context.Context, in DecideBillInput) (models.Bill, error) {
	var bill models.Bill
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&bill, in.BillID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return exception.ErrRecordNotFound
			}
			return err
		}
		if !decisionAllowedFrom(in.Decision, bill.ApprovalStatus) {
			return exception.ErrBillNotPending
		}

		updates := map[string]any{
			"approval_status": decisionStatus(in.Decision),
			"approval_note":   in.Note,
		}
		if in.Decision == DecisionApprove {
			bookNo, receiptNo, err := nextBillNumbers(tx, bill.StoreID, bill.Type)
			if err != nil {
				return err
			}
			year, err := numberYear(tx)
			if err != nil {
				return err
			}
			updates["number_year"] = year
			updates["book_no"] = bookNo
			updates["receipt_no"] = receiptNo
			updates["approved_at"] = time.Now()
			updates["approved_by"] = in.ActorID
			if bill.Type == models.BillTypeReceipt {
				updates["fulfillment_type"] = in.Fulfillment.FulfillmentType
				updates["fulfillment_supplier_id"] = in.Fulfillment.FulfillmentSupplierID
				if in.ShipDate != nil {
					updates["delivery_status"] = models.DeliveryWaiting
					updates["ship_date"] = in.ShipDate
					if err := addScheduledEvent(tx, bill.ID, in.ShipDate, in.ActorID); err != nil {
						return err
					}
				}
			}
		}
		if err := tx.Model(&models.Bill{}).Where("id = ?", bill.ID).Updates(updates).Error; err != nil {
			return err
		}
		return addApprovalEvent(tx, bill.ID, decisionEvent(in.Decision), in.Note, in.ActorID)
	})
	if err != nil {
		switch err {
		case exception.ErrRecordNotFound, exception.ErrBillNotPending, exception.ErrBillSequenceMissing:
			return bill, err
		}
		r.logger.Error(err.Error())
		exception.SqlErrorMessage = err.Error()
		return bill, exception.ErrDbQueryStatement
	}

	if err = preloadBillDetail(r.db).First(&bill, in.BillID).Error; err != nil {
		return bill, err
	}
	return bill, nil
}

// PendingApprovalCount is how many live bills wait for an admin.
func (r Repository) PendingApprovalCount(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Bill{}).Where("approval_status = ?", models.BillApprovalPending).Count(&count).Error
	return count, err
}

// approverRecipient is someone notified of bills waiting for approval.
type approverRecipient struct {
	Email     string
	FirstName string
}

// ApproverRecipients is every active user whose role may approve bills
// (bill:approve) and has an email.
func (r Repository) ApproverRecipients(ctx context.Context) ([]approverRecipient, error) {
	rows := make([]approverRecipient, 0)
	err := r.db.WithContext(ctx).Raw(`
		SELECT DISTINCT u.email, u.first_name
		FROM tbl_users u
		JOIN tbl_roles_permissions rp ON rp.role_id = u.role_id
		JOIN tbl_permissions p ON p.id = rp.permission_id
		WHERE p.name = ? AND u.is_active AND u.deleted_at IS NULL AND u.email <> ''
	`, models.PermBillApprove).Scan(&rows).Error
	return rows, err
}

// CreatorRecipient is the user who issued the bill, when still active and
// with an email; nil otherwise.
func (r Repository) CreatorRecipient(ctx context.Context, billID int) (*approverRecipient, error) {
	rows := make([]approverRecipient, 0, 1)
	err := r.db.WithContext(ctx).Raw(`
		SELECT u.email, u.first_name
		FROM tbl_bills b
		JOIN tbl_users u ON u.id = b.created_by
		WHERE b.id = ? AND u.is_active AND u.deleted_at IS NULL AND u.email <> ''
	`, billID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// DecideBill validates and applies an admin's decision on a bill
// (bill:approve — checked by the route). Approving a receipt bill needs its
// fulfillment channel, same rules as creating one. Field errors are for a
// 400; ErrRecordNotFound / ErrBillNotPending otherwise.
func (s Service) DecideBill(ctx context.Context, id int, decision string, dto *dtos.DecideBill, a *access.Access) (*responses.BillDetailResponse, []exception.ParameterError, error) {
	note, fieldErrors := validateDecisionNote(decision, dto.Note)

	fulfillment := dto.Fulfillment
	var shipDate *time.Time
	if decision == DecisionApprove {
		current, err := s.billRepository().GetBillByID(ctx, id, nil, false)
		if err != nil {
			return nil, nil, err
		}
		if current.Type == models.BillTypeReceipt {
			errs, err := checkFulfillment(ctx, current.Type, current.CustomerID, &fulfillment, s.billRepository().SupplierExists)
			if err != nil {
				return nil, nil, err
			}
			fieldErrors = append(fieldErrors, errs...)
			if len(fieldErrors) == 0 {
				if shipDate, fieldErrors, err = s.shipDateFor(ctx, fulfillment, time.Now()); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	if len(fieldErrors) > 0 {
		return nil, fieldErrors, nil
	}

	actor := a.UserID
	bill, err := s.billRepository().DecideBill(ctx, DecideBillInput{
		BillID:      id,
		Decision:    decision,
		Note:        note,
		ActorID:     &actor,
		Fulfillment: fulfillment,
		ShipDate:    shipDate,
	})
	if err != nil {
		return nil, nil, err
	}
	s.notifyCreatorOfDecision(bill.ID, decision, note)
	return new(responses.BillDetailResponse).Make(bill), nil, nil
}

// PendingApprovalCount — see Repository.PendingApprovalCount.
func (s Service) PendingApprovalCount(ctx context.Context) (int64, error) {
	return s.billRepository().PendingApprovalCount(ctx)
}
