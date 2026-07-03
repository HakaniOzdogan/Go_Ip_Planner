package service

import (
	"context"
	"testing"
	"time"

	"go-ip-calculator/backend/internal/repository"
)

func TestCalculationServiceSavesHistory(t *testing.T) {
	repo := newFakeRepo()
	service := NewCalculationService(repo, 1024, true)

	response, err := service.Calculate(context.Background(), CalculateRequest{
		Address: "192.168.0.1",
		Mask:    "24",
	})
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}
	if response.ID == "" {
		t.Fatal("expected history id")
	}

	list, err := service.List(context.Background(), 20, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if list.Pagination.Total != 1 {
		t.Fatalf("total got %d", list.Pagination.Total)
	}
}

type fakeRepo struct {
	items map[string]*repository.Calculation
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{items: map[string]*repository.Calculation{}}
}

func (r *fakeRepo) Create(ctx context.Context, calculation *repository.Calculation) error {
	_ = ctx
	calculation.CreatedAt = time.Now().UTC()
	r.items[calculation.ID] = calculation
	return nil
}

func (r *fakeRepo) FindByID(ctx context.Context, id string) (*repository.Calculation, error) {
	_ = ctx
	item, ok := r.items[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return item, nil
}

func (r *fakeRepo) List(ctx context.Context, limit, offset int) ([]repository.Calculation, int64, error) {
	_ = ctx
	items := make([]repository.Calculation, 0, len(r.items))
	for _, item := range r.items {
		items = append(items, *item)
	}
	return items, int64(len(items)), nil
}

func (r *fakeRepo) Delete(ctx context.Context, id string) error {
	_ = ctx
	if _, ok := r.items[id]; !ok {
		return repository.ErrNotFound
	}
	delete(r.items, id)
	return nil
}

func (r *fakeRepo) SetFavorite(ctx context.Context, id string, favorite bool, note string) error {
	_ = ctx
	item, ok := r.items[id]
	if !ok {
		return repository.ErrNotFound
	}
	item.IsFavorite = favorite
	item.FavoriteNote = note
	return nil
}

func (r *fakeRepo) CreateExport(ctx context.Context, export *repository.CalculationExport) error {
	_ = ctx
	_ = export
	return nil
}
