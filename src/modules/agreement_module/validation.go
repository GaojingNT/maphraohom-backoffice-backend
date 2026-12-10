package agreement_module

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

var (
	phonePattern = regexp.MustCompile(`^[0-9+\-\s()]+$`)
	nonDigits    = regexp.MustCompile(`[^0-9]`)
)

// collapse trims s and squeezes runs of whitespace to one space.
func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

// normalize tidies a submission in place: trims every text field, keeps
// only the digits of the national ID and the account number.
func normalize(d *AgreementData) {
	d.FirstName = collapse(d.FirstName)
	d.LastName = collapse(d.LastName)
	d.Nickname = collapse(d.Nickname)
	d.BirthDate = strings.TrimSpace(d.BirthDate)
	d.NationalID = models.NormalizeNationalID(d.NationalID)
	d.Phone = strings.TrimSpace(d.Phone)
	d.LineID = strings.TrimSpace(d.LineID)
	d.Address = strings.TrimSpace(d.Address)
	d.EmergencyName = collapse(d.EmergencyName)
	d.EmergencyRelation = collapse(d.EmergencyRelation)
	d.EmergencyPhone = strings.TrimSpace(d.EmergencyPhone)
	d.BankName = collapse(d.BankName)
	d.BankBranch = collapse(d.BankBranch)
	d.BankAccountNo = nonDigits.ReplaceAllString(d.BankAccountNo, "")
	d.BankAccountName = collapse(d.BankAccountName)
	d.BankBookImage = strings.TrimSpace(d.BankBookImage)
	d.IDCardImage = strings.TrimSpace(d.IDCardImage)
}

// FullName is how the signature must read: first and last name.
func FullName(d AgreementData) string { return collapse(d.FirstName + " " + d.LastName) }

// validateSubmit checks a normalized submission for userID. now is
// injected for tests. Returns every failing field.
func validateSubmit(dto SubmitAgreement, userID int, now time.Time) []exception.ParameterError {
	var errs []exception.ParameterError
	fail := func(field, tag string) {
		errs = append(errs, exception.ParameterError{FailedField: field, Tag: tag})
	}
	text := func(field, v string, required bool, max int) {
		switch {
		case required && v == "":
			fail(field, "required")
		case utf8.RuneCountInString(v) > max:
			fail(field, "max")
		}
	}
	phone := func(field, v string) {
		if v == "" {
			fail(field, "required")
		} else if !phonePattern.MatchString(v) || len(nonDigits.ReplaceAllString(v, "")) < 9 || len(v) > 30 {
			fail(field, "phone")
		}
	}
	d := dto.AgreementData

	text("firstName", d.FirstName, true, 100)
	text("lastName", d.LastName, true, 100)
	text("nickname", d.Nickname, false, 100)

	if d.BirthDate == "" {
		fail("birthDate", "required")
	} else if born, err := time.Parse("2006-01-02", d.BirthDate); err != nil {
		fail("birthDate", "date")
	} else if born.Year() < 1900 || born.After(now.AddDate(-15, 0, 0)) {
		fail("birthDate", "range")
	}

	if d.NationalID == "" {
		fail("nationalId", "required")
	} else if !models.ValidNationalID(d.NationalID) {
		fail("nationalId", "thai_national_id")
	}

	phone("phone", d.Phone)
	text("lineId", d.LineID, false, 100)
	text("address", d.Address, true, 1000)
	text("emergencyName", d.EmergencyName, true, 200)
	text("emergencyRelation", d.EmergencyRelation, true, 100)
	phone("emergencyPhone", d.EmergencyPhone)

	text("bankName", d.BankName, true, 100)
	text("bankBranch", d.BankBranch, true, 150)
	if d.BankAccountNo == "" {
		fail("bankAccountNo", "required")
	} else if n := len(d.BankAccountNo); n < 10 || n > 15 {
		fail("bankAccountNo", "bank_account")
	}
	text("bankAccountName", d.BankAccountName, true, 200)

	prefix := models.AgreementFilePrefix(userID)
	image := func(field, key string) {
		if key == "" {
			fail(field, "required")
		} else if !strings.HasPrefix(key, prefix) || strings.Contains(key, "..") {
			fail(field, "agreement_file")
		}
	}
	image("bankBookImage", d.BankBookImage)
	image("idCardImage", d.IDCardImage)

	if !dto.CertifyBank {
		fail("certifyBank", "accepted")
	}
	if !dto.AcceptTerms {
		fail("acceptTerms", "accepted")
	}
	if !dto.AcceptPdpa {
		fail("acceptPdpa", "accepted")
	}
	if signed := collapse(dto.SignedName); signed == "" {
		fail("signedName", "required")
	} else if d.FirstName != "" && d.LastName != "" && signed != FullName(d) {
		fail("signedName", "matches_name")
	}
	return errs
}

// maskAccount keeps the last 4 digits: 1234567890 → xxxxxx7890.
func maskAccount(no string) string {
	if len(no) <= 4 {
		return no
	}
	return strings.Repeat("x", len(no)-4) + no[len(no)-4:]
}
