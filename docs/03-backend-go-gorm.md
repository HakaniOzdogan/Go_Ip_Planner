# Backend Yapısı - Go + GORM

Bu dosya backend uygulamasının katmanlarını tanımlar.

## Amaç

Backend şu sorumlulukları üstlenir:

- IP hesaplama request'lerini almak.
- Input validasyonunu domain modülüyle yapmak.
- Hesaplama sonucunu üretmek.
- İstenirse hesaplama geçmişini GORM ile kaydetmek.
- Favori hesaplamaları yönetmek.
- Host ihtiyacına göre CIDR önerisi üretmek.
- Karşılaştırma ve export akışlarını servis etmek.
- Vue frontend için JSON API sağlamak.

## Önerilen teknoloji

- Go
- GORM
- PostgreSQL veya SQLite
- HTTP router olarak Gin, Echo veya standart `net/http`
- Migration için GORM AutoMigrate veya ayrı migration aracı

İlk kurulumda SQLite daha hızlı geliştirme sağlar. Üretim hedefi varsa PostgreSQL'e geçmek kolay kalır.

## Önerilen klasör yapısı

```text
backend/
+-- cmd/api/main.go
+-- internal/
|   +-- config/
|   +-- database/
|   +-- domain/subnet/
|   +-- repository/
|   +-- service/
|   +-- transport/http/
+-- go.mod
```

## Katmanlar

### Domain

Dosya: `backend/internal/domain/subnet`

Saf hesaplama kuralları burada yer alır. Dış dünyaya bağımlı değildir.

### Service

Dosya: `backend/internal/service`

Service katmanı domain hesaplamayı çağırır ve gerekiyorsa repository ile geçmiş kaydı oluşturur.

Sorumluluklar:

- Domain input hazırlama
- Domain result alma
- Persistence kararını uygulama
- API response modeline dönüşüm için veri hazırlama
- Karşılaştırma modu için iki plan sonucunu karşılaştırma
- Export formatlarını üretme
- Host ihtiyacına göre öneri akışını yönetme

### Repository

Dosya: `backend/internal/repository`

GORM ile veritabanı işlemlerini yapar.

Sorumluluklar:

- Calculation history create
- Calculation history list
- Calculation history detail
- Calculation history delete

### Transport HTTP

Dosya: `backend/internal/transport/http`

Router, handler ve middleware bu katmanda olur.

Sorumluluklar:

- JSON request decode
- HTTP status seçimi
- Error response üretimi
- Service çağırma

## Backend akışı

```text
Vue Form
  -> POST /api/v1/ip-calculations
  -> HTTP Handler
  -> Calculation Service
  -> Domain Subnet Calculator
  -> GORM Repository optional save
  -> JSON Response
```

## İleri endpoint akışları

Host önerici:

```text
Vue Host Planner
  -> POST /api/v1/ip-plans/suggest
  -> Planning Service
  -> Domain host requirement calculator
  -> JSON Response
```

Karşılaştırma:

```text
Vue Compare View
  -> POST /api/v1/ip-plans/compare
  -> Planning Service
  -> Domain calculator x 2
  -> Difference summary
  -> JSON Response
```

Export:

```text
Vue Result Actions
  -> GET /api/v1/ip-calculations/{id}/export?format=csv
  -> Export Service
  -> Stored ResultJSON or recalculated result
  -> Download response
```

## Ortam değişkenleri

Önerilen değişkenler:

```text
APP_ENV=development
HTTP_PORT=8080
DATABASE_DSN=ipcalc.db
DATABASE_DRIVER=sqlite
CORS_ALLOWED_ORIGINS=http://localhost:5173
CALCULATION_HISTORY_ENABLED=true
MAX_SUBNET_RESULTS=1024
ENABLE_LIVE_PREVIEW=true
ENABLE_EXPORTS=true
```

## Middleware

İlk sürüm için:

- CORS
- Request logging
- Panic recovery
- JSON error standardization

Sonraki sürüm için:

- Rate limit
- Authentication
- Request ID
- Export download logging

## Hata response standardı

```json
{
  "error": {
    "code": "INVALID_MASK",
    "message": "Netmask 0 ile 32 arasında olmalıdır.",
    "details": {
      "field": "mask"
    }
  }
}
```

## İlk yapılacak backend işleri

1. `go mod init`
2. Domain subnet paketini oluştur
3. HTTP server ayağa kaldır
4. Calculation endpoint'ini ekle
5. GORM bağlantısını kur
6. Calculation history modelini migrate et
7. CORS ayarını Vue dev server için aç
8. Host önerici endpoint'ini ekle
9. Karşılaştırma endpoint'ini ekle
10. Export endpoint'lerini ekle

## Backend kabul kriterleri

- `POST /api/v1/ip-calculations` geçerli inputta `200 OK` döner.
- Geçersiz IP veya maskede `400 Bad Request` döner.
- Domain testleri veritabanı olmadan geçer.
- History aktifse hesaplama sonucu veritabanına kaydedilir.
- History pasifse hesaplama yine çalışır.
