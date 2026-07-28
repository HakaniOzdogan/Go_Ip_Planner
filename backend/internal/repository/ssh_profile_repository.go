package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

var ErrSSHProfileNotFound = errors.New("ssh profile not found")

type SSHProfileRepository interface {
	Create(ctx context.Context, profile *SSHProfile) error
	FindByID(ctx context.Context, id string) (*SSHProfile, error)
	List(ctx context.Context) ([]SSHProfile, error)
	Delete(ctx context.Context, id string) error
}

type GormSSHProfileRepository struct {
	db *gorm.DB
}

func NewGormSSHProfileRepository(db *gorm.DB) *GormSSHProfileRepository {
	return &GormSSHProfileRepository{db: db}
}

func (r *GormSSHProfileRepository) Create(ctx context.Context, profile *SSHProfile) error {
	return r.db.WithContext(ctx).Create(profile).Error
}

func (r *GormSSHProfileRepository) FindByID(ctx context.Context, id string) (*SSHProfile, error) {
	var profile SSHProfile
	err := r.db.WithContext(ctx).First(&profile, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSSHProfileNotFound
	}
	if err != nil {
		return nil, err
	}
	return &profile, nil
}

func (r *GormSSHProfileRepository) List(ctx context.Context) ([]SSHProfile, error) {
	var items []SSHProfile
	err := r.db.WithContext(ctx).Order("created_at desc").Find(&items).Error
	return items, err
}

func (r *GormSSHProfileRepository) Delete(ctx context.Context, id string) error {
	result := r.db.WithContext(ctx).Delete(&SSHProfile{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrSSHProfileNotFound
	}
	return nil
}
