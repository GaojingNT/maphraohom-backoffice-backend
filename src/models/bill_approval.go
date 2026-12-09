package models

import "time"

// Approval status of a bill (bills.approval_status). Bills an agent issues
// wait for an admin: they carry no book/receipt number (0/0) until approved,
// and only approved bills count anywhere (targets, reports, stock, supplier
// statements) or can be printed. Bills from before this existed, and every
// bill an admin issues, are approved.
const (
	BillApprovalPending  = "pending"  // waiting for an admin
	BillApprovalReturned = "returned" // sent back to the agent to fix
	BillApprovalRejected = "rejected" // final — never counts
	BillApprovalApproved = "approved"
)

// IsValidBillApproval reports whether s is one of the approval statuses.
func IsValidBillApproval(s string) bool {
	switch s {
	case BillApprovalPending, BillApprovalReturned, BillApprovalRejected, BillApprovalApproved:
		return true
	}
	return false
}

// BillApprovalAgentEditable reports whether the bill's owner (without
// bill:approve) may still edit or cancel it: only before an admin's
// decision, or after it was sent back.
func BillApprovalAgentEditable(s string) bool {
	return s == BillApprovalPending || s == BillApprovalReturned
}

// Approval history actions (bill_approval_events.action).
const (
	BillEventSubmitted   = "submitted"   // agent created the bill
	BillEventResubmitted = "resubmitted" // agent edited a returned bill
	BillEventApproved    = "approved"
	BillEventReturned    = "returned"
	BillEventRejected    = "rejected"
)

// BillApprovalEvent is one step of a bill's approval history, oldest first.
// Never edited or deleted.
type BillApprovalEvent struct {
	ID        int       `json:"id" gorm:"column:id;primaryKey;autoIncrement;"`
	BillID    int       `json:"billId" gorm:"column:bill_id;not null;index;"`
	Bill      *Bill     `json:"-" gorm:"foreignKey:BillID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	Action    string    `json:"action" gorm:"column:action;size:20;not null;"`
	Note      string    `json:"note" gorm:"column:note;size:500;not null;default:'';"`
	ActorID   *int      `json:"actorId" gorm:"column:actor_id;null;"`
	Actor     *User     `json:"-" gorm:"foreignKey:ActorID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	CreatedAt time.Time `json:"createdAt" gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP;"`
}
