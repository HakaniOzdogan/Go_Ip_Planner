package repository

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestGormCalculationRepositoryCreateListFindDelete(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&Calculation{}, &CalculationExport{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := NewGormCalculationRepository(db)
	ctx := context.Background()

	calculation := &Calculation{
		ID:          "calc_test",
		Address:     "192.168.0.1",
		Mask:        "24",
		Network:     "192.168.0.0/24",
		Broadcast:   "192.168.0.255",
		HostMin:     "192.168.0.1",
		HostMax:     "192.168.0.254",
		HostsPerNet: 254,
		ClassName:   "Class C",
		IsPrivate:   true,
	}

	if err := repo.Create(ctx, calculation); err != nil {
		t.Fatalf("create: %v", err)
	}

	found, err := repo.FindByID(ctx, "calc_test")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if found.Network != "192.168.0.0/24" {
		t.Fatalf("network got %s", found.Network)
	}

	items, total, err := repo.List(ctx, 20, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("list total=%d len=%d", total, len(items))
	}

	if err := repo.SetFavorite(ctx, "calc_test", true, "office vlan"); err != nil {
		t.Fatalf("favorite: %v", err)
	}

	if err := repo.Delete(ctx, "calc_test"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if _, err := repo.FindByID(ctx, "calc_test"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
