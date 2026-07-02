# API Kontratı

Bu dosya Vue frontend ile Go backend arasındaki JSON sözleşmesini tanımlar.

## Base URL

```text
http://localhost:8080/api/v1
```

## Hesaplama oluştur

```http
POST /ip-calculations
```

### Request

```json
{
  "address": "192.168.0.1",
  "mask": "24",
  "secondaryMask": "26",
  "saveHistory": true
}
```

Alanlar:

- `address`: Zorunlu IPv4 address.
- `mask`: Zorunlu CIDR veya dotted decimal netmask.
- `secondaryMask`: Opsiyonel CIDR veya dotted decimal netmask.
- `saveHistory`: Opsiyonel. Default değer backend config'e göre belirlenir.

### Response

```json
{
  "id": "optional-history-id",
  "input": {
    "address": "192.168.0.1",
    "mask": "24",
    "secondaryMask": "26"
  },
  "result": {
    "address": {
      "value": "192.168.0.1",
      "binary": "11000000.10101000.00000000.00000001"
    },
    "netmask": {
      "value": "255.255.255.0",
      "prefix": 24,
      "binary": "11111111.11111111.11111111.00000000"
    },
    "wildcard": {
      "value": "0.0.0.255",
      "binary": "00000000.00000000.00000000.11111111"
    },
    "network": {
      "value": "192.168.0.0",
      "cidr": "192.168.0.0/24",
      "binary": "11000000.10101000.00000000.00000000"
    },
    "broadcast": {
      "value": "192.168.0.255",
      "binary": "11000000.10101000.00000000.11111111"
    },
    "hostMin": {
      "value": "192.168.0.1",
      "binary": "11000000.10101000.00000000.00000001"
    },
    "hostMax": {
      "value": "192.168.0.254",
      "binary": "11000000.10101000.00000000.11111110"
    },
    "hostsPerNet": 254,
    "className": "Class C",
    "isPrivate": true,
    "subnets": [
      {
        "network": "192.168.0.0/26",
        "broadcast": "192.168.0.63",
        "hostMin": "192.168.0.1",
        "hostMax": "192.168.0.62",
        "hostsPerNet": 62
      }
    ],
    "subnetSummary": {
      "subnetCount": 4,
      "totalUsableHosts": 248
    }
  },
  "createdAt": "2026-07-02T13:00:00Z"
}
```

## Geçmiş listele

```http
GET /ip-calculations?limit=20&offset=0
```

### Response

```json
{
  "items": [
    {
      "id": "calc_123",
      "address": "192.168.0.1",
      "mask": "24",
      "secondaryMask": "26",
      "network": "192.168.0.0/24",
      "createdAt": "2026-07-02T13:00:00Z"
    }
  ],
  "pagination": {
    "limit": 20,
    "offset": 0,
    "total": 1
  }
}
```

## Geçmiş detayı

```http
GET /ip-calculations/{id}
```

Kaydedilmiş hesaplamanın tam sonucunu döner.

## Geçmiş sil

```http
DELETE /ip-calculations/{id}
```

Başarılı durumda:

```http
204 No Content
```

## Host ihtiyacına göre öneri

```http
POST /ip-plans/suggest
```

### Request

```json
{
  "requiredHosts": 50,
  "baseNetwork": "192.168.0.0/24"
}
```

`baseNetwork` opsiyoneldir. Girilirse önerilen subnet'in ana network içine sığıp sığmadığı kontrol edilir.

### Response

```json
{
  "requiredHosts": 50,
  "suggestedPrefix": 26,
  "suggestedMask": "255.255.255.192",
  "usableHosts": 62,
  "wastedHosts": 12,
  "fitsBaseNetwork": true
}
```

## Plan karşılaştır

```http
POST /ip-plans/compare
```

### Request

```json
{
  "plans": [
    {
      "label": "Plan A",
      "address": "192.168.0.1",
      "mask": "24",
      "secondaryMask": "25"
    },
    {
      "label": "Plan B",
      "address": "192.168.0.1",
      "mask": "24",
      "secondaryMask": "26"
    }
  ]
}
```

### Response

```json
{
  "plans": [
    {
      "label": "Plan A",
      "subnetCount": 2,
      "hostsPerSubnet": 126,
      "totalUsableHosts": 252
    },
    {
      "label": "Plan B",
      "subnetCount": 4,
      "hostsPerSubnet": 62,
      "totalUsableHosts": 248
    }
  ],
  "summary": {
    "highestSubnetCount": "Plan B",
    "highestHostsPerSubnet": "Plan A"
  }
}
```

## Export

```http
GET /ip-calculations/{id}/export?format=csv
GET /ip-calculations/{id}/export?format=json
GET /ip-calculations/{id}/export?format=txt
```

Export için kayıtlı history ID kullanılabilir. Kayıt yoksa frontend anlık sonucu local olarak kopyalama veya indirme formatına çevirebilir.

## Paylaşılabilir link

Frontend route örneği:

```text
/calculate?ip=192.168.0.1&mask=24&secondary=26
```

Bu route backend endpoint'i değildir. Vue bu query değerlerini okuyup formu doldurur ve hesaplama isteğini tetikler.

## Error response

```json
{
  "error": {
    "code": "INVALID_IP",
    "message": "Geçerli bir IPv4 adresi giriniz.",
    "details": {
      "field": "address"
    }
  }
}
```

## HTTP status kararları

- `200 OK`: Hesaplama başarılı.
- `201 Created`: Eğer ayrı bir create semantiği istenirse kullanılabilir.
- `204 No Content`: Silme başarılı.
- `400 Bad Request`: Input geçersiz.
- `404 Not Found`: Geçmiş kaydı bulunamadı.
- `413 Payload Too Large`: Subnet sonucu limitten büyük.
- `422 Unprocessable Entity`: Planlama isteği geçerli ama uygulanabilir değil.
- `500 Internal Server Error`: Beklenmeyen sistem hatası.

## Frontend notları

Frontend response içindeki `result` alanını tek kaynak olarak kullanmalıdır. Binary ve subnet rendering backend response'una göre yapılır. Frontend tekrar hesaplama yapmaz; sadece form validasyonu ve kullanıcı deneyimi için yüzeysel kontroller uygular.
