package models

import (
	"database/sql"

	"gorm.io/gorm"
)

type User struct {
	BaseModel
	// BaseAuditorModel // For user management, we need to know who created and updated the user

	// Fields
	Email                  string        `json:"email" gorm:"column:email;size:100;uniqueIndex;not null;"`
	FirstName              string        `json:"firstName" gorm:"column:first_name;size:100;"`
	LastName               string        `json:"lastName" gorm:"column:last_name;size:100;"`
	Password               string        `json:"-" gorm:"column:password;type:text;"`
	ResetPasswordToken     string        `json:"-" gorm:"column:reset_password_token;type:text;"`
	ResetPasswordExpiredAt *sql.NullTime `json:"-" gorm:"column:reset_password_expired_at;type:timestamp;"`

	// Signature is a MinIO object key only — never a full URL. It's printed
	// on every receipt this user exports (moved here from Store, so the
	// signature belongs to the person issuing the document, not the shop).
	Signature string `json:"signature" gorm:"column:signature;size:255;"`

	// Personal details. Phone and the avatar (a MinIO object key, like
	// Signature) are self-editable; Address and NationalID are set by an
	// admin only (permission profile.identity:update). NationalID is
	// sensitive: json:"-" everywhere, and only responses for users holding
	// that permission ever include it — never an agent.
	Phone      string `json:"-" gorm:"column:phone;size:30;"`
	Address    string `json:"-" gorm:"column:address;type:text;"`
	NationalID string `json:"-" gorm:"column:national_id;size:13;"`
	Avatar     string `json:"-" gorm:"column:avatar;size:255;"`

	// Onboarding details an agent fills in on first sign-in (the agreement
	// form — see AgentAgreement). These are the person's CURRENT details,
	// the one place the app reads them from; each signed agreement keeps its
	// own frozen snapshot for the PDF. All sensitive: json:"-", returned
	// only to the user themselves and to admins.
	Nickname          string `json:"-" gorm:"column:nickname;size:100;not null;default:'';"`
	BirthDate         string `json:"-" gorm:"column:birth_date;size:10;not null;default:'';"` // YYYY-MM-DD (ค.ศ.)
	LineID            string `json:"-" gorm:"column:line_id;size:100;not null;default:'';"`
	EmergencyName     string `json:"-" gorm:"column:emergency_name;size:200;not null;default:'';"`
	EmergencyRelation string `json:"-" gorm:"column:emergency_relation;size:100;not null;default:'';"`
	EmergencyPhone    string `json:"-" gorm:"column:emergency_phone;size:30;not null;default:'';"`
	BankName          string `json:"-" gorm:"column:bank_name;size:100;not null;default:'';"`
	BankBranch        string `json:"-" gorm:"column:bank_branch;size:150;not null;default:'';"`
	BankAccountNo     string `json:"-" gorm:"column:bank_account_no;size:20;not null;default:'';"` // digits only
	BankAccountName   string `json:"-" gorm:"column:bank_account_name;size:200;not null;default:'';"`
	// Private object keys under agreements/<userID>/ — served only through
	// GET /api/v1/agreement-files/*, never the public files proxy.
	BankBookImage string `json:"-" gorm:"column:bank_book_image;size:255;not null;default:'';"`
	IDCardImage   string `json:"-" gorm:"column:id_card_image;size:255;not null;default:'';"`

	// CreatedByID is the admin who created this user (set when an agent is
	// created). On an agent's receipts they are the authorised signatory.
	//
	// Deliberately NOT named CreatedBy: Bill.Creator and others declare
	// foreignKey:CreatedBy, and a User field of that name makes GORM read
	// them as "has one" (users.created_by -> bills.id) instead of belongs-to.
	CreatedByID   *int  `json:"-" gorm:"column:created_by;null;"`
	CreatedByUser *User `json:"-" gorm:"foreignKey:CreatedByID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`

	// User has only one role
	RoleID *int  `json:"roleId,omitempty" gorm:"column:role_id;null;"`
	Role   *Role `json:"role,omitempty" gorm:"foreignKey:RoleID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`

	// Stores this user owns — many-to-many through tbl_user_stores (a store
	// can have several owners, and an owner several stores).
	Stores []Store `json:"stores,omitempty" gorm:"many2many:user_stores;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	// IsActive false blocks sign-in and every authenticated request
	// (deactivated agent) while keeping the user, their bills and their
	// customers — unlike a soft delete, it can be turned back on.
	IsActive bool `json:"isActive" gorm:"column:is_active;not null;default:true;"`

	// Soft delete
	DeletedAt gorm.DeletedAt `json:"-" gorm:"column:deleted_at;index;"`
}

// Check if user has role
func (m *User) HasRole(role string) bool {
	// Check preload
	if m.Role == nil {
		return false
	}

	return m.Role.Name == role
}

// Check if user has permission
func (m *User) HasPermission(permission string) bool {
	// Check preload
	if m.Role == nil {
		return false
	}

	for _, rolePermission := range m.Role.Permissions {
		if rolePermission.Name == permission {
			return true
		}
	}

	return false
}

// User searchable attributes
func UserSearchable() []string {
	return []string{"email", "first_name", "last_name"}
}
