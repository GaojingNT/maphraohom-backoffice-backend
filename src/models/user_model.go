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
