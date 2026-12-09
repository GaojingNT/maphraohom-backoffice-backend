package dtos

type (
	SignInDto struct {
		Username string `json:"username" form:"username" query:"username" validate:"required,email"`
		Password string `json:"password" form:"password" query:"password" validate:"required,min=8"`
	}
	ForgotPasswordDto struct {
		Email string `json:"email" form:"email" query:"email" validate:"required,max=50,email"`
	}
	ResetPasswordDto struct {
		Email              string `json:"email" form:"email" query:"email" validate:"required,max=50,email"`
		Password           string `json:"password" form:"password" query:"password" validate:"required,min=8"`
		ConfirmPassword    string `json:"confirmPassword" form:"confirmPassword" query:"confirmPassword" validate:"required,min=8"`
		ResetPasswordToken string `json:"resetPasswordToken" form:"resetPasswordToken" query:"resetPasswordToken" validate:"required"`
	}
	EncryptPasswordDto struct {
		Password string `json:"password" form:"password" query:"password" validate:"required,min=8"`
	}
	// UpdateProfileDto is the JSON body of PUT /api/v1/auth/profile. The
	// signature is uploaded through its own endpoint
	// (PUT /api/v1/auth/profile/signature).
	//
	// Everyone may change name and phone. Email, address and national ID
	// are changed only by users with permission profile.identity:update
	// (admins) — for anyone else they're ignored. Address and NationalID
	// are pointers: nil leaves the stored value as it is, "" clears it.
	UpdateProfileDto struct {
		FirstName  string  `json:"firstName" form:"firstName" validate:"max=100"`
		LastName   string  `json:"lastName" form:"lastName" validate:"max=100"`
		Phone      string  `json:"phone" form:"phone" validate:"max=30"`
		Email      string  `json:"email" form:"email" validate:"omitempty,max=100,email"`
		Address    *string `json:"address" form:"address"`
		NationalID *string `json:"nationalId" form:"nationalId"`
	}

	// ChangePasswordDto is the JSON body of PUT /api/v1/auth/profile/password.
	ChangePasswordDto struct {
		CurrentPassword string `json:"currentPassword" form:"currentPassword" validate:"required"`
		NewPassword     string `json:"newPassword" form:"newPassword" validate:"required,min=8,max=100"`
		ConfirmPassword string `json:"confirmPassword" form:"confirmPassword" validate:"required"`
	}
)
