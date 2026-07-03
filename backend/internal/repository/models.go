package repository

import "time"

type Calculation struct {
	ID            string `gorm:"primaryKey" json:"id"`
	Address       string `gorm:"size:45;not null" json:"address"`
	Mask          string `gorm:"size:64;not null" json:"mask"`
	SecondaryMask string `gorm:"size:64" json:"secondaryMask"`

	Network     string `gorm:"size:64;not null;index" json:"network"`
	Broadcast   string `gorm:"size:45;not null" json:"broadcast"`
	HostMin     string `gorm:"size:45" json:"hostMin"`
	HostMax     string `gorm:"size:45" json:"hostMax"`
	HostsPerNet uint64 `json:"hostsPerNet"`
	ClassName   string `gorm:"size:32" json:"className"`
	IsPrivate   bool   `gorm:"index" json:"isPrivate"`

	IsFavorite   bool   `gorm:"index" json:"isFavorite"`
	FavoriteNote string `gorm:"size:255" json:"favoriteNote"`

	ResultJSON []byte    `gorm:"type:json" json:"-"`
	CreatedAt  time.Time `gorm:"index" json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type CalculationExport struct {
	ID            string `gorm:"primaryKey"`
	CalculationID string `gorm:"index;not null"`
	Format        string `gorm:"size:16;not null"`
	CreatedAt     time.Time
}
