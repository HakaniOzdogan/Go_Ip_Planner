package repository

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

var ErrNotFound = errors.New("calculation not found")

type CalculationRepository interface {
	Create(ctx context.Context, calculation *Calculation) error
	FindByID(ctx context.Context, id string) (*Calculation, error)
	List(ctx context.Context, limit, offset int) ([]Calculation, int64, error)
	Delete(ctx context.Context, id string) error
	SetFavorite(ctx context.Context, id string, favorite bool, note string) error
	CreateExport(ctx context.Context, export *CalculationExport) error
}

type GormCalculationRepository struct {
	db *gorm.DB
}

func NewGormCalculationRepository(db *gorm.DB) *GormCalculationRepository {
	return &GormCalculationRepository{db: db}
}

func (r *GormCalculationRepository) Create(ctx context.Context, calculation *Calculation) error {
	return r.db.WithContext(ctx).Create(calculation).Error
}

func (r *GormCalculationRepository) FindByID(ctx context.Context, id string) (*Calculation, error) {
	var calculation Calculation
	err := r.db.WithContext(ctx).First(&calculation, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &calculation, nil
}

func (r *GormCalculationRepository) List(ctx context.Context, limit, offset int) ([]Calculation, int64, error) {
	var total int64
	if err := r.db.WithContext(ctx).Model(&Calculation{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []Calculation
	err := r.db.WithContext(ctx).
		Order("created_at desc").
		Limit(limit).
		Offset(offset).
		Find(&items).Error
	return items, total, err
}

func (r *GormCalculationRepository) Delete(ctx context.Context, id string) error {
	result := r.db.WithContext(ctx).Delete(&Calculation{}, "id = ?", id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *GormCalculationRepository) SetFavorite(ctx context.Context, id string, favorite bool, note string) error {
	result := r.db.WithContext(ctx).Model(&Calculation{}).
		Where("id = ?", id).
		Updates(map[string]any{"is_favorite": favorite, "favorite_note": note})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *GormCalculationRepository) CreateExport(ctx context.Context, export *CalculationExport) error {
	return r.db.WithContext(ctx).Create(export).Error
}
