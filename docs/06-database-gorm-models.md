# GORM Veri Modeli

Bu dosya hesaplama geçmişi ve ileride genişleyebilecek kayıtlar için GORM model tasarımını tanımlar.

## Temel yaklaşım

Subnet hesaplama işlemi stateless yapılabilir. Bu yüzden veritabanı hesaplama için zorunlu değildir.

GORM şu amaçlarla kullanılmalıdır:

- Hesaplama geçmişi
- Kullanıcının favori hesaplamaları
- Daha sonra kullanıcı hesabı veya proje bazlı kayıtlar
- Denetim ve analiz kayıtları
- Export geçmişi veya kullanım istatistikleri

## İlk sürüm modeli

### Calculation

```go
type Calculation struct {
    ID            string `gorm:"primaryKey"`
    Address       string `gorm:"size:45;not null"`
    Mask          string `gorm:"size:64;not null"`
    SecondaryMask string `gorm:"size:64"`

    Network       string `gorm:"size:64;not null"`
    Broadcast     string `gorm:"size:45;not null"`
    HostMin       string `gorm:"size:45"`
    HostMax       string `gorm:"size:45"`
    HostsPerNet   uint64
    ClassName     string `gorm:"size:32"`
    IsPrivate     bool
    IsFavorite    bool
    FavoriteNote  string `gorm:"size:255"`

    ResultJSON    []byte `gorm:"type:json"`
    CreatedAt     time.Time
    UpdatedAt     time.Time
}
```

`ResultJSON` alanı, frontend'e dönen tam hesaplama sonucunu saklamak için kullanılabilir. Bu sayede geçmiş detayı tekrar hesaplanmadan gösterilebilir.

SQLite kullanılacaksa `type:json` yerine text tabanlı saklama gerekebilir.

### CalculationSubnet

İkinci maske sonuçlarını ayrı sorgulamak istersek:

```go
type CalculationSubnet struct {
    ID            string `gorm:"primaryKey"`
    CalculationID string `gorm:"index;not null"`
    Network       string `gorm:"size:64;not null"`
    Broadcast     string `gorm:"size:45;not null"`
    HostMin       string `gorm:"size:45"`
    HostMax       string `gorm:"size:45"`
    HostsPerNet   uint64
    SortOrder     int
    CreatedAt     time.Time
}
```

İlk sürümde subnetleri sadece `ResultJSON` içinde tutmak yeterli olabilir. Çok sorgulama ihtiyacı doğarsa ayrı tabloya geçilir.

## İndeksler

Önerilen indeksler:

- `created_at`
- `address`
- `network`
- `is_private`

History ekranında en sık sorgu son kayıtlardır:

```sql
ORDER BY created_at DESC LIMIT 20
```

## Migration stratejisi

Geliştirme aşamasında:

- `AutoMigrate` yeterli olabilir.

Üretim benzeri ortamda:

- Versiyonlu migration dosyaları tercih edilmelidir.

## Repository kontratı

```go
type CalculationRepository interface {
    Create(ctx context.Context, calculation *Calculation) error
    FindByID(ctx context.Context, id string) (*Calculation, error)
    List(ctx context.Context, limit, offset int) ([]Calculation, int64, error)
    Delete(ctx context.Context, id string) error
    SetFavorite(ctx context.Context, id string, favorite bool, note string) error
}
```

## Favoriler

Favori özelliği için ilk aşamada `Calculation` tablosuna `IsFavorite` ve `FavoriteNote` alanları eklemek yeterlidir.

İleride kullanıcı hesabı eklenirse favoriler ayrı tabloya taşınabilir:

```go
type FavoriteCalculation struct {
    ID            string `gorm:"primaryKey"`
    CalculationID string `gorm:"index;not null"`
    UserID        string `gorm:"index"`
    Note          string `gorm:"size:255"`
    CreatedAt     time.Time
}
```

## Export kayıtları

Export kullanımını izlemek istersek opsiyonel tablo:

```go
type CalculationExport struct {
    ID            string `gorm:"primaryKey"`
    CalculationID string `gorm:"index;not null"`
    Format        string `gorm:"size:16;not null"`
    CreatedAt     time.Time
}
```

İlk sürümde export tablosu zorunlu değildir.

## Veri saklama kararları

Saklanacak alanlar:

- Raw input
- Özet çıktı
- Tam response JSON
- Tarih bilgisi

Saklanmayacak alanlar:

- Kullanıcının local UI state'i
- Geçici validasyon hataları
- Backend internal hata detayları
- Canlı önizleme sırasında başarısız olan geçici denemeler

## Kabul kriterleri

- Uygulama ilk açıldığında migration çalışabilmeli.
- Hesaplama başarılı olunca history aktifse kayıt oluşmalı.
- History listesi yeni kayıtları en üstte göstermeli.
- Detay endpoint'i tam response JSON dönebilmeli.
- Repository testleri geçici test veritabanı ile çalışabilmeli.
- Favori işaretleme history kaydını bozmadan çalışmalı.
