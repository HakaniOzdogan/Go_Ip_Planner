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

// SSHProfile is a saved Bulk Port Audit "remote server" connection — Host/
// Port/Username/AuthMode are plain (shown back in the UI so a saved profile
// can be picked from a list), but EncryptedSecret (the password or private
// key PEM) is AES-256-GCM encrypted at rest and never serialized to JSON —
// it's only decrypted server-side when a profile is actually used to
// connect (see ssh_profile_crypto.go).
type SSHProfile struct {
	ID              string `gorm:"primaryKey" json:"id"`
	Name            string `gorm:"size:100;not null" json:"name"`
	Host            string `gorm:"size:255;not null" json:"host"`
	Port            int    `json:"port"`
	Username        string `gorm:"size:100;not null" json:"username"`
	AuthMode        string `gorm:"size:20;not null" json:"authMode"` // "password" | "key"
	EncryptedSecret []byte `gorm:"type:blob" json:"-"`

	CreatedAt time.Time `gorm:"index" json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
