package database

import (
	"fmt"

	"github.com/glebarez/sqlite"
	"go-ip-calculator/backend/internal/repository"
	"gorm.io/gorm"
)

func Open(driver, dsn string) (*gorm.DB, error) {
	switch driver {
	case "", "sqlite":
		return gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	default:
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}
}

func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&repository.Calculation{},
		&repository.CalculationExport{},
		&repository.SSHProfile{},
	)
}
