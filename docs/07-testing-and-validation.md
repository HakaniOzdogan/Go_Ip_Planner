# Test ve Doğrulama Planı

Bu dosya projenin hesaplama doğruluğunu, API davranışını ve Vue arayüzünü nasıl doğrulayacağımızı tanımlar.

## Test piramidi

Öncelik sırası:

1. Domain unit testleri
2. API handler ve service testleri
3. Repository testleri
4. Frontend component testleri
5. Uçtan uca smoke test
6. Planlama ve export senaryoları

## Domain testleri

En önemli test katmanı burasıdır. Çünkü subnet hesaplama sonucu tüm ürünün merkezidir.

Test edilecek örnekler:

| Input | Beklenen |
| --- | --- |
| `192.168.0.1/24` | network `192.168.0.0`, broadcast `192.168.0.255`, hosts `254` |
| `192.168.0.1/24 -> /26` | 4 subnet, toplam usable host `248` |
| `10.0.0.1/8` | private `true`, class `Class A` |
| `8.8.8.8/32` | tek adres özel durumu |
| `192.168.0.0/31` | point-to-point özel durumu |
| `255.0.255.0` mask | invalid mask |
| required host `50` | önerilen prefix `/26` |

## API testleri

Test edilecek endpointler:

- `POST /api/v1/ip-calculations`
- `GET /api/v1/ip-calculations`
- `GET /api/v1/ip-calculations/{id}`
- `DELETE /api/v1/ip-calculations/{id}`

Örnek senaryolar:

- Geçerli request `200 OK` döner.
- Geçersiz IP `400 Bad Request` döner.
- Geçersiz mask `400 Bad Request` döner.
- Subnet limit aşımı `413 Payload Too Large` döner.
- Bulunmayan history ID `404 Not Found` döner.
- Host önerici `50` host için `/26` döner.
- Karşılaştırma endpoint'i iki plan için özet üretir.
- Export endpoint'i istenen formatta response döner.

## Repository testleri

SQLite in-memory veya geçici dosya DB kullanılabilir.

Testler:

- Create calculation
- Find by ID
- List with pagination
- Delete
- ResultJSON saklama ve geri okuma

## Frontend testleri

Vitest ile:

- Form input binding
- Submit event
- Loading state
- Error rendering
- ResultSummary rendering
- SubnetTable satır sayısı
- SubnetMap blok sayısı
- EducationPanel aç/kapat davranışı
- HostPlanner öneri sonucu
- ComparePlans metrikleri
- ExportActions komutları

## Uçtan uca smoke test

İlk E2E senaryo:

1. Frontend açılır.
2. Address alanına `192.168.0.1` yazılır.
3. Mask alanına `24` yazılır.
4. Secondary mask alanına `26` yazılır.
5. Hesapla butonuna basılır.
6. Network `192.168.0.0/24` görünür.
7. Subnet tablosunda 4 satır görünür.

İleri E2E senaryolar:

1. Kullanıcı 50 host ihtiyacı girer.
2. Sistem `/26` önerir.
3. Kullanıcı `/25` ve `/26` planlarını karşılaştırır.
4. Kullanıcı sonucu JSON olarak export eder.
5. Kullanıcı paylaşılabilir linki açınca form aynı değerlerle dolar.

## Referans karşılaştırma

Referans ekrandan alınan temel beklenenler:

- `192.168.0.1/24` için wildcard `0.0.0.255`
- `192.168.0.1/24` için host aralığı `192.168.0.1 - 192.168.0.254`
- `/24 -> /26` için subnet sayısı `4`
- `/26` subnet başına usable host `62`
- 50 host ihtiyacında en küçük uygun subnet `/26`

## Doğruluk riskleri

Dikkat edilmesi gereken alanlar:

- `/31` ve `/32` özel durumları
- Dotted decimal mask validasyonu
- Binary gösterimde prefix ayrımı
- Host sayısı hesabında overflow
- Çok büyük subnet listesi üretimi
- Class bilgisi ile CIDR bilgisinin karıştırılması
- Canlı önizlemede gereksiz API çağrısı
- Export formatlarında veri kaybı
- Karşılaştırma modunda farklı ana networklerin yanlış yorumlanması

## CI hedefi

İleride CI eklenirse minimum komutlar:

```text
go test ./...
npm run test
npm run build
```

## Bitirme kriterleri

- Domain unit testleri referans örneklerle geçer.
- API testleri validasyon ve başarı akışlarını kapsar.
- Frontend testleri temel ekran durumlarını kapsar.
- Manuel smoke testte referans örnek doğru görünür.
