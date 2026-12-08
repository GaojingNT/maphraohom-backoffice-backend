// Package agent_module manages sales agents (users with the agent role):
// their accounts and store, their monthly targets, and the per-agent
// performance dashboard.
package agent_module

import (
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/pkg/database"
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

func (c Controller) repo() Repository { return Repository{db: c.m.db} }
