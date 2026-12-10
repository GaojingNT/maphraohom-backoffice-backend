// Package agreement_module is the agent agreement (หนังสือข้อตกลงการทำงาน
// ออนไลน์): the form an agent fills in and signs on first sign-in, its
// private documents (bank book, ID card), and the admin side — review,
// mark verified, ask to fill in again.
//
// The agent's details are written to tbl_users (their current details);
// each signing is a row in tbl_agent_agreements with the consent evidence
// and a frozen snapshot of the details for the PDF.
package agreement_module

import (
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/pkg/database"
	"maphraohom.app/maphraohom-backoffice/pkg/logger"
	"maphraohom.app/maphraohom-backoffice/pkg/storage"
)

type (
	module struct {
		db *gorm.DB
	}
	Controller struct {
		m *module
	}
)

func NewModule() module {
	return module{db: database.CurrentDatabase()}
}

func (m *module) Controller() Controller {
	return Controller{m: m}
}

func (c Controller) service() Service {
	return Service{db: c.m.db, fs: storage.CurrentFileStorage(), log: logger.CurrentLogger()}
}

// Service holds the agreement logic.
type Service struct {
	db  *gorm.DB
	fs  *storage.FileSystem
	log *logger.Logger
}
