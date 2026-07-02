# Domain Modülü - Subnet Hesaplama Motoru

Bu dosya Go tarafındaki saf hesaplama çekirdeğini tanımlar.

## Amaç

Subnet hesaplama motoru hiçbir framework'e bağlı olmamalıdır. Bu modül:

- HTTP bilmez.
- GORM bilmez.
- JSON bilmez.
- Vue için özel format üretmez.

Sadece input alır, doğrular, hesaplar ve domain result döndürür.

## Önerilen paket

```text
backend/internal/domain/subnet/
+-- calculator.go
+-- parser.go
+-- binary.go
+-- classify.go
+-- private.go
+-- errors.go
+-- calculator_test.go
```

## Temel tipler

```go
type CalculateInput struct {
    Address       string
    Mask          string
    SecondaryMask string
}

type CalculationResult struct {
    Address    IPLine
    Netmask    MaskLine
    Wildcard   IPLine
    Network    NetworkLine
    Broadcast  IPLine
    HostMin    IPLine
    HostMax    IPLine
    HostsPerNet uint64
    ClassName  string
    IsPrivate  bool
    Subnets    []SubnetResult
}
```

## Hesaplama kuralları

IPv4 adresi `uint32` olarak ele alınmalıdır.

Temel işlemler:

- `network = ip & mask`
- `broadcast = network | ^mask`
- `wildcard = ^mask`
- `/31` ve `/32` özel durumları ayrıca ele alınmalı
- normal ağlarda `hostMin = network + 1`
- normal ağlarda `hostMax = broadcast - 1`
- normal ağlarda `hosts = 2^(32-prefix) - 2`

## Netmask parsing

Desteklenecek formatlar:

- `24`
- `/24`
- `255.255.255.0`

Dotted decimal mask kontrolünde bitler soldan sağa kesintisiz `1`, sonra kesintisiz `0` olmalıdır.

Geçersiz örnekler:

- `255.0.255.0`
- `33`
- `/abc`
- `255.255.255.1`

## IP sınıfı

IPv4 class bilgisi ilk oktete göre hesaplanır:

- Class A: `0-127`
- Class B: `128-191`
- Class C: `192-223`
- Class D: `224-239`
- Class E: `240-255`

Not: Modern ağlarda CIDR esas alınır, fakat referans ekran eğitim amacıyla class bilgisini gösterir.

## Private network tespiti

RFC1918 aralıkları:

- `10.0.0.0/8`
- `172.16.0.0/12`
- `192.168.0.0/16`

Result içinde `IsPrivate` boolean olarak dönmelidir.

## Binary çıktı modeli

Binary gösterim frontend'e ham string olarak değil, segmentlenmiş veri olarak gönderilmelidir.

Önerilen yapı:

```go
type BinaryView struct {
    Full        string
    Octets      []string
    PrefixBits  int
    NetworkPart string
    HostPart    string
}
```

Frontend bu yapı ile network/host ayrımını renklendirebilir.

## Subnet üretimi

İkinci maske doluysa:

- `secondaryPrefix > primaryPrefix` ise subnet listesi üretilir.
- `secondaryPrefix < primaryPrefix` ise supernet sonucu üretilebilir.
- `secondaryPrefix == primaryPrefix` ise subnet listesi boş döner ve uyarı üretilebilir.

Subnet sayısı:

```text
2 ^ (secondaryPrefix - primaryPrefix)
```

Subnet step:

```text
2 ^ (32 - secondaryPrefix)
```

Çok büyük listelerde backend limit koymalıdır. İlk sürüm için önerilen limit: `1024` subnet.

## Host ihtiyacına göre CIDR önerisi

Planlama yardımcısı için domain katmanında saf bir öneri fonksiyonu bulunmalıdır.

Input:

- Gerekli minimum usable host sayısı
- Opsiyonel ana network prefix'i

Output:

- Önerilen prefix
- Subnet başına usable host
- Boşa kalan host sayısı

Kural:

```text
usableHosts(prefix) >= requiredHosts
```

Bu koşulu sağlayan en dar prefix seçilir.

Örnek:

- `requiredHosts = 50` için öneri `/26`
- `/26` usable host sayısı `62`
- boşa kalan host sayısı `12`

## Karşılaştırma hesapları

Karşılaştırma modu için domain katmanı iki ayrı hesaplama sonucunu yan yana üretmek yerine her planı ayrı ayrı hesaplar. Fark analizi service katmanında yapılır.

Karşılaştırılacak metrikler:

- Subnet sayısı
- Subnet başına usable host
- Toplam usable host
- Prefix farkı
- Subnet listesi limit durumu

## Domain hata tipleri

Önerilen hata kodları:

- `INVALID_IP`
- `INVALID_MASK`
- `INVALID_SECONDARY_MASK`
- `NON_CONTIGUOUS_MASK`
- `SUBNET_LIMIT_EXCEEDED`
- `UNSUPPORTED_IP_VERSION`

Bu kodlar API katmanında HTTP status ve kullanıcı mesajına çevrilir.

## Test matrisi

Öncelikli testler:

- `192.168.0.1/24`
- `10.0.0.1/8`
- `172.16.5.10/12`
- `8.8.8.8/32`
- `192.168.0.0/31`
- dotted decimal mask: `255.255.255.0`
- invalid mask: `255.0.255.0`
- subnet split: `/24` -> `/26`
