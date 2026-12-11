package agreement_module

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/pkg/imagevalidate"
	"maphraohom.app/maphraohom-backoffice/src/mailer"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Document kinds an agent uploads (POST /me/agreement/files, form "kind").
const (
	KindBankBook = "bank_book"
	KindIDCard   = "id_card"
)

var errNotAgent = errors.New("only agents sign the agent agreement")

// FileURL is the private route an agreement document is served from.
func FileURL(key string) string {
	if key == "" {
		return ""
	}
	return "/api/v1/agreement-files/" + key
}

func dataFromUser(u models.User) AgreementData {
	return AgreementData{
		FirstName: u.FirstName, LastName: u.LastName, Nickname: u.Nickname,
		BirthDate: u.BirthDate, NationalID: u.NationalID, Phone: u.Phone,
		LineID: u.LineID, Address: u.Address,
		EmergencyName: u.EmergencyName, EmergencyRelation: u.EmergencyRelation, EmergencyPhone: u.EmergencyPhone,
		BankName: u.BankName, BankBranch: u.BankBranch, BankAccountNo: u.BankAccountNo, BankAccountName: u.BankAccountName,
		BankBookImage: u.BankBookImage, IDCardImage: u.IDCardImage,
	}
}

// dataResponse shapes d for the client; masked hides the account number
// and the national ID (an agent's own view once signed).
func dataResponse(d AgreementData, masked bool) DataResponse {
	if masked {
		d.BankAccountNo = maskAccount(d.BankAccountNo)
		d.NationalID = models.MaskNationalID(d.NationalID)
	}
	return DataResponse{AgreementData: d, BankBookImageURL: FileURL(d.BankBookImage), IDCardImageURL: FileURL(d.IDCardImage)}
}

func userName(u *models.User) string {
	if u == nil {
		return ""
	}
	return collapse(u.FirstName + " " + u.LastName)
}

func recordResponse(row models.AgentAgreement, masked bool) RecordResponse {
	var d AgreementData
	_ = json.Unmarshal([]byte(row.Data), &d)
	return RecordResponse{
		ID: row.ID, Version: row.Version, Status: row.Status,
		AcceptTerms: row.AcceptTerms, AcceptPdpa: row.AcceptPdpa, CertifyBank: row.CertifyBank,
		SignedName: row.SignedName, SignedAt: row.SignedAt,
		IPAddress: row.IPAddress, UserAgent: row.UserAgent,
		VerifiedAt: row.VerifiedAt, VerifiedBy: userName(row.VerifiedBy),
		ReopenedAt: row.ReopenedAt, ReopenedBy: userName(row.ReopenedBy), ReopenNote: row.ReopenNote,
		Data: dataResponse(d, masked),
	}
}

func (s Service) history(userID int) ([]models.AgentAgreement, error) {
	rows := make([]models.AgentAgreement, 0)
	err := s.db.Preload("VerifiedBy").Preload("ReopenedBy").
		Where("user_id = ?", userID).Order("id DESC").Find(&rows).Error
	return rows, err
}

// MyAgreement is GET /me/agreement for the signed-in user.
func (s Service) MyAgreement(userID int, role string) (MyAgreementResponse, error) {
	var user models.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return MyAgreementResponse{}, err
	}
	required, err := models.AgreementRequired(s.db, userID, role)
	if err != nil {
		return MyAgreementResponse{}, err
	}
	rows, err := s.history(userID)
	if err != nil {
		return MyAgreementResponse{}, err
	}
	resp := MyAgreementResponse{Required: required, Version: models.AgreementVersion, Data: dataResponse(dataFromUser(user), !required)}
	if len(rows) > 0 {
		latest := recordResponse(rows[0], true)
		resp.Latest = &latest
	}
	return resp, nil
}

// Upload stores one agreement document under the agent's private folder
// and returns its key; it is attached to the user only on submit.
func (s Service) Upload(userID int, role string, kind string, file *multipart.FileHeader) (UploadResponse, error) {
	if role != models.RoleAgent {
		return UploadResponse{}, errNotAgent
	}
	if file.Size > imagevalidate.MaxFileSize {
		return UploadResponse{}, exception.ErrImageFileTooLarge
	}
	ext, err := imagevalidate.DetectExtension(file)
	if err != nil {
		if errors.Is(err, imagevalidate.ErrUnsupported) {
			return UploadResponse{}, exception.ErrUnsupportedImageType
		}
		return UploadResponse{}, err
	}
	folder := strings.TrimSuffix(models.AgreementFilePrefix(userID), "/")
	name := kind + "-" + uuid.New().String() + ext
	if err := s.fs.Put(context.Background(), folder, name, file); err != nil {
		return UploadResponse{}, err
	}
	key := folder + "/" + name
	return UploadResponse{Key: key, URL: FileURL(key)}, nil
}

// Submit saves the agent's details to tbl_users and records the signing.
// dto must already be normalized and validated. A second submission while
// the current version is signed is ErrAgreementAlreadySigned.
func (s Service) Submit(userID int, role string, dto SubmitAgreement, ip, forwardedFor, userAgent string, now time.Time) (models.AgentAgreement, error) {
	var row models.AgentAgreement
	if role != models.RoleAgent {
		return row, errNotAgent
	}
	data, err := json.Marshal(dto.AgreementData)
	if err != nil {
		return row, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// Lock the user so two submits at once can't both pass the check.
		var user models.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}
		required, err := models.AgreementRequired(tx, userID, role)
		if err != nil {
			return err
		}
		if !required {
			return exception.ErrAgreementAlreadySigned
		}
		d := dto.AgreementData
		if err := tx.Model(&models.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
			"first_name": d.FirstName, "last_name": d.LastName, "nickname": d.Nickname,
			"birth_date": d.BirthDate, "national_id": d.NationalID, "phone": d.Phone,
			"line_id": d.LineID, "address": d.Address,
			"emergency_name": d.EmergencyName, "emergency_relation": d.EmergencyRelation, "emergency_phone": d.EmergencyPhone,
			"bank_name": d.BankName, "bank_branch": d.BankBranch, "bank_account_no": d.BankAccountNo, "bank_account_name": d.BankAccountName,
			"bank_book_image": d.BankBookImage, "id_card_image": d.IDCardImage,
		}).Error; err != nil {
			return err
		}
		row = models.AgentAgreement{
			UserID: userID, Version: models.AgreementVersion, Status: models.AgreementSigned,
			AcceptTerms: dto.AcceptTerms, AcceptPdpa: dto.AcceptPdpa, CertifyBank: dto.CertifyBank,
			SignedName: collapse(dto.SignedName), SignedAt: now,
			IPAddress: truncate(ip, 64), ForwardedFor: truncate(forwardedFor, 255), UserAgent: truncate(userAgent, 500),
			Data: string(data),
		}
		return tx.Create(&row).Error
	})
	return row, err
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}

func (s Service) agent(id int) (models.User, error) {
	var user models.User
	err := s.db.Preload("Role").First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (user.Role == nil || user.Role.Name != models.RoleAgent)) {
		return user, exception.ErrRecordNotFound
	}
	return user, err
}

// AgentAgreement is GET /agents/:id/agreement (admins).
func (s Service) AgentAgreement(agentID int) (AgentAgreementResponse, error) {
	user, err := s.agent(agentID)
	if err != nil {
		return AgentAgreementResponse{}, err
	}
	required, err := models.AgreementRequired(s.db, agentID, models.RoleAgent)
	if err != nil {
		return AgentAgreementResponse{}, err
	}
	rows, err := s.history(agentID)
	if err != nil {
		return AgentAgreementResponse{}, err
	}
	resp := AgentAgreementResponse{
		Required: required, Version: models.AgreementVersion,
		Status:  models.AgreementStatusOf(rows),
		Current: dataResponse(dataFromUser(user), false),
		History: make([]RecordResponse, 0, len(rows)),
	}
	for _, r := range rows {
		resp.History = append(resp.History, recordResponse(r, false))
	}
	return resp, nil
}

// latestActive is the agent's newest signed or verified row.
func latestActive(tx *gorm.DB, agentID int) (models.AgentAgreement, error) {
	var row models.AgentAgreement
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND status IN ?", agentID, []string{models.AgreementSigned, models.AgreementVerified}).
		Order("id DESC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, exception.ErrAgreementNotSigned
	}
	return row, err
}

// Verify marks the agent's signed agreement as checked by admin `by`.
// Verifying an already verified one is a no-op; changed tells the two apart.
func (s Service) Verify(agentID, by int, now time.Time) (changed bool, err error) {
	if _, err := s.agent(agentID); err != nil {
		return false, err
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		row, err := latestActive(tx, agentID)
		if err != nil {
			return err
		}
		if row.Status == models.AgreementVerified {
			return nil
		}
		changed = true
		return tx.Model(&row).Updates(map[string]interface{}{"status": models.AgreementVerified, "verified_by": by, "verified_at": now}).Error
	})
	return changed && err == nil, err
}

// Reopen asks the agent to fill the agreement in again: their signed row
// becomes reopened (kept as history) and they are gated until they sign
// a new one.
func (s Service) Reopen(agentID, by int, note string, now time.Time) error {
	if _, err := s.agent(agentID); err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		row, err := latestActive(tx, agentID)
		if err != nil {
			return err
		}
		return tx.Model(&row).Updates(map[string]interface{}{"status": models.AgreementReopened, "reopened_by": by, "reopened_at": now, "reopen_note": note}).Error
	})
}

// adminRecipients is who hears about a new signing: the admin who created
// the agent, or every active admin when that isn't recorded (or they are
// gone).
func (s Service) adminRecipients(agentID int) ([]models.User, error) {
	var agent models.User
	if err := s.db.First(&agent, agentID).Error; err != nil {
		return nil, err
	}
	admins := func(q *gorm.DB) *gorm.DB {
		return q.Joins("JOIN tbl_roles ON tbl_roles.id = tbl_users.role_id AND tbl_roles.deleted_at IS NULL").
			Where("tbl_roles.name = ? AND tbl_users.is_active = ?", models.RoleAdmin, true)
	}
	out := make([]models.User, 0)
	if agent.CreatedByID != nil {
		if err := admins(s.db.Model(&models.User{})).Where("tbl_users.id = ?", *agent.CreatedByID).Find(&out).Error; err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		if err := admins(s.db.Model(&models.User{})).Find(&out).Error; err != nil {
			return nil, err
		}
	}
	return out, nil
}

// notifySigned emails, in the background, the agent who signed (a welcome
// with the app link) and the admins (there are documents to check). The
// agent goes first — they are on the "done" screen waiting for it — and a
// failure on one side never stops the other.
func (s Service) notifySigned(agentID int, frontendURL string) {
	go func() {
		var agent models.User
		if err := s.db.First(&agent, agentID).Error; err != nil {
			s.log.Error(fmt.Sprintf("[Agreement] load agent %d: %v", agentID, err))
			return
		}
		s.sendMail(agentID, []models.User{agent}, buildWelcomeMail(agent, frontendURL))

		recipients, err := s.adminRecipients(agentID)
		if err != nil {
			s.log.Error(fmt.Sprintf("[Agreement] recipients for agent %d: %v", agentID, err))
			return
		}
		s.sendMail(agentID, recipients, buildSignedMail(agent, frontendURL))
	}()
}

// notifyAgent emails an active agent in the background; build gets the
// agent as stored.
func (s Service) notifyAgent(agentID int, build func(agent models.User) mailer.Message) {
	go func() {
		var agent models.User
		if err := s.db.First(&agent, agentID).Error; err != nil {
			s.log.Error(fmt.Sprintf("[Agreement] load agent %d: %v", agentID, err))
			return
		}
		if !agent.IsActive {
			return
		}
		s.sendMail(agentID, []models.User{agent}, build(agent))
	}()
}
