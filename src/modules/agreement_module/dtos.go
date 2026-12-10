package agreement_module

import "time"

// AgreementData is what the agent fills in — their details as stored on
// tbl_users, and the snapshot frozen into each signed agreement. Image
// fields are object keys under agreements/<userID>/.
type AgreementData struct {
	FirstName         string `json:"firstName"`
	LastName          string `json:"lastName"`
	Nickname          string `json:"nickname"`
	BirthDate         string `json:"birthDate"` // YYYY-MM-DD (ค.ศ.)
	NationalID        string `json:"nationalId"`
	Phone             string `json:"phone"`
	LineID            string `json:"lineId"`
	Address           string `json:"address"`
	EmergencyName     string `json:"emergencyName"`
	EmergencyRelation string `json:"emergencyRelation"`
	EmergencyPhone    string `json:"emergencyPhone"`
	BankName          string `json:"bankName"`
	BankBranch        string `json:"bankBranch"`
	BankAccountNo     string `json:"bankAccountNo"`
	BankAccountName   string `json:"bankAccountName"`
	BankBookImage     string `json:"bankBookImage"`
	IDCardImage       string `json:"idCardImage"`
}

// SubmitAgreement is POST /me/agreement: the details plus the consent
// boxes and the typed signature.
type SubmitAgreement struct {
	AgreementData
	AcceptTerms bool   `json:"acceptTerms"`
	AcceptPdpa  bool   `json:"acceptPdpa"`
	CertifyBank bool   `json:"certifyBank"`
	SignedName  string `json:"signedName"`
}

// ReopenAgreement is POST /agents/:id/agreement/reopen.
type ReopenAgreement struct {
	Note string `json:"note"`
}

// DataResponse is AgreementData for the client: image keys become URLs
// (the private agreement-files route), and the keys are kept so a re-fill
// can reuse a document without uploading it again.
type DataResponse struct {
	AgreementData
	BankBookImageURL string `json:"bankBookImageUrl"`
	IDCardImageURL   string `json:"idCardImageUrl"`
}

// RecordResponse is one signing (a tbl_agent_agreements row).
type RecordResponse struct {
	ID          int          `json:"id"`
	Version     string       `json:"version"`
	Status      string       `json:"status"`
	AcceptTerms bool         `json:"acceptTerms"`
	AcceptPdpa  bool         `json:"acceptPdpa"`
	CertifyBank bool         `json:"certifyBank"`
	SignedName  string       `json:"signedName"`
	SignedAt    time.Time    `json:"signedAt"`
	IPAddress   string       `json:"ipAddress"`
	UserAgent   string       `json:"userAgent"`
	VerifiedAt  *time.Time   `json:"verifiedAt"`
	VerifiedBy  string       `json:"verifiedBy"`
	ReopenedAt  *time.Time   `json:"reopenedAt"`
	ReopenedBy  string       `json:"reopenedBy"`
	ReopenNote  string       `json:"reopenNote"`
	Data        DataResponse `json:"data"`
}

// MyAgreementResponse is GET /me/agreement. Data is the agent's own
// current details: in full while they still have to fill the form in (to
// prefill it), masked (account number, national ID) once signed.
type MyAgreementResponse struct {
	Required bool            `json:"required"`
	Version  string          `json:"version"`
	Latest   *RecordResponse `json:"latest"`
	Data     DataResponse    `json:"data"`
}

// AgentAgreementResponse is GET /agents/:id/agreement (admins): the
// agent's current details in full, and every signing, newest first.
type AgentAgreementResponse struct {
	Required bool             `json:"required"`
	Status   string           `json:"status"`
	Version  string           `json:"version"`
	Current  DataResponse     `json:"current"`
	History  []RecordResponse `json:"history"`
}

// UploadResponse is POST /me/agreement/files.
type UploadResponse struct {
	Key string `json:"key"`
	URL string `json:"url"`
}
