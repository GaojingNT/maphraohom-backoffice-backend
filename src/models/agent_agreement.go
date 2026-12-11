package models

import (
	"os"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// AgreementVersion is the agent agreement (หนังสือข้อตกลงการทำงานออนไลน์)
// currently in force. Bump it when the agreement text changes (ข้อ 6):
// every agent then has to accept the new version on their next request.
// The frontend keeps each version's full text, keyed by this value.
// v2: ข้อ 1.1 salary range 10,000–30,000 (v1 said 20,000–30,000).
const AgreementVersion = "v2"

// Agreement statuses (tbl_agent_agreements.status).
const (
	AgreementSigned   = "signed"   // the agent accepted and signed
	AgreementVerified = "verified" // an admin checked the documents
	AgreementReopened = "reopened" // an admin asked the agent to fill it in again
)

// AgentAgreement is one signing of the agent agreement — the evidence of
// consent (ข้อ 5.3), never the person's current details (those live on
// tbl_users). Rows are never deleted; re-filling adds a new row and the
// old one stays as history with status reopened. Data is a frozen JSON
// snapshot of what the agent certified when signing, so a signed PDF
// never changes when their details change later.
type AgentAgreement struct {
	BaseModel

	UserID int   `json:"userId" gorm:"column:user_id;not null;index;"`
	User   *User `json:"-" gorm:"foreignKey:UserID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`

	Version string `json:"version" gorm:"column:version;size:20;not null;"`
	Status  string `json:"status" gorm:"column:status;size:20;not null;index;"`

	AcceptTerms bool   `json:"acceptTerms" gorm:"column:accept_terms;not null;"`
	AcceptPdpa  bool   `json:"acceptPdpa" gorm:"column:accept_pdpa;not null;"`
	CertifyBank bool   `json:"certifyBank" gorm:"column:certify_bank;not null;"`
	SignedName  string `json:"signedName" gorm:"column:signed_name;size:255;not null;"`

	SignedAt     time.Time `json:"signedAt" gorm:"column:signed_at;not null;"`
	IPAddress    string    `json:"ipAddress" gorm:"column:ip_address;size:64;not null;default:'';"`
	ForwardedFor string    `json:"-" gorm:"column:forwarded_for;size:255;not null;default:'';"`
	UserAgent    string    `json:"userAgent" gorm:"column:user_agent;size:500;not null;default:'';"`

	// Data is the AgreementData snapshot (JSON).
	Data string `json:"-" gorm:"column:data;type:jsonb;not null;"`

	VerifiedByID *int       `json:"-" gorm:"column:verified_by;null;"`
	VerifiedBy   *User      `json:"-" gorm:"foreignKey:VerifiedByID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	VerifiedAt   *time.Time `json:"verifiedAt" gorm:"column:verified_at;null;"`
	ReopenedByID *int       `json:"-" gorm:"column:reopened_by;null;"`
	ReopenedBy   *User      `json:"-" gorm:"foreignKey:ReopenedByID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	ReopenedAt   *time.Time `json:"reopenedAt" gorm:"column:reopened_at;null;"`
	ReopenNote   string     `json:"reopenNote" gorm:"column:reopen_note;size:500;not null;default:'';"`
}

// AgreementGateEnabled reports whether agents must accept the agreement
// before using the app. On unless AGENT_AGREEMENT_REQUIRED=false — the
// switch exists so the backend can ship before the frontend form does.
func AgreementGateEnabled() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("AGENT_AGREEMENT_REQUIRED")), "false")
}

// AgreementRequired reports whether the user still has to accept the
// current agreement version: only agents, only while the gate is on, and
// only when they have no signed (or verified) row for that version.
func AgreementRequired(db *gorm.DB, userID int, role string) (bool, error) {
	if role != RoleAgent || !AgreementGateEnabled() {
		return false, nil
	}
	var n int64
	err := db.Model(&AgentAgreement{}).
		Where("user_id = ? AND version = ? AND status IN ?", userID, AgreementVersion, []string{AgreementSigned, AgreementVerified}).
		Count(&n).Error
	return n == 0, err
}

// AgreementFilePrefix is the private folder an agent's agreement documents
// are stored under.
func AgreementFilePrefix(userID int) string {
	return "agreements/" + strconv.Itoa(userID) + "/"
}

// Agreement statuses as the admin list shows them: the newest row's
// status, or one of these.
const (
	AgreementNone     = "none"     // never signed
	AgreementOutdated = "outdated" // signed an older version
)

// AgreementStatusOf is the status for an agent's rows, newest first.
func AgreementStatusOf(rows []AgentAgreement) string {
	if len(rows) == 0 {
		return AgreementNone
	}
	latest := rows[0]
	if latest.Status != AgreementReopened && latest.Version != AgreementVersion {
		return AgreementOutdated
	}
	return latest.Status
}

// AgreementStatuses returns AgreementStatusOf for each of userIDs (users
// without a row map to AgreementNone).
func AgreementStatuses(db *gorm.DB, userIDs []int) (map[int]string, error) {
	out := make(map[int]string, len(userIDs))
	for _, id := range userIDs {
		out[id] = AgreementNone
	}
	if len(userIDs) == 0 {
		return out, nil
	}
	rows := make([]AgentAgreement, 0)
	if err := db.Raw(`SELECT DISTINCT ON (user_id) id, user_id, status, version
		FROM tbl_agent_agreements WHERE user_id IN ? ORDER BY user_id, id DESC`, userIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.UserID] = AgreementStatusOf([]AgentAgreement{r})
	}
	return out, nil
}
