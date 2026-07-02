# Master Plan - Go + GORM + Vue IP Subnet Calculator

Bu dosya, `jodies.de/ipcalc` referansındaki subnet hesaplama ekranını temel alarak projenin hangi yapılarla, hangi sırayla geliştirileceğini anlatır.

## Referans kaynaklar

- Ana ekran: https://jodies.de/ipcalc
- CGI wrapper ve ekran davranışı: https://jodies.de/ipcalc_cgi
- Referans projenin GitHub deposu: https://github.com/kjokjo/ipcalc

## Hedef ürün

Kullanıcı bir IP adresi, ana netmask ve isteğe bağlı ikinci netmask girerek aşağıdaki çıktıları alabilmelidir:

- Address
- Netmask ve CIDR prefix
- Cisco wildcard mask
- Network address
- Broadcast address
- HostMin ve HostMax
- Hosts/Net
- IP sınıfı
- RFC1918 private network bilgisi
- Binary gösterim
- İkinci netmask girilirse subnet veya supernet listesi

İlk sürüm IPv4 odaklı ilerler. IPv6 desteği ayrı bir geliştirme fazı olarak tutulur.

## Devreye girme sırası

1. Referans analizi
   - Dosya: [01-reference-jodies-ipcalc.md](01-reference-jodies-ipcalc.md)
   - Amaç: Ekranda hangi inputlar, outputlar ve davranışlar olduğunu netleştirmek.

2. Domain hesaplama motoru
   - Dosya: [02-domain-subnet-engine.md](02-domain-subnet-engine.md)
   - Amaç: Go içinde saf, test edilebilir IPv4 subnet hesaplama çekirdeğini kurmak.
   - Not: Bu katman GORM, HTTP veya Vue bilmez.

3. API kontratı
   - Dosya: [04-api-contract.md](04-api-contract.md)
   - Amaç: Frontend ve backend arasında kullanılacak request/response formatlarını sabitlemek.

4. Backend servis yapısı
   - Dosya: [03-backend-go-gorm.md](03-backend-go-gorm.md)
   - Amaç: HTTP handler, service, repository ve domain katmanlarını ayırmak.

5. GORM veri modeli
   - Dosya: [06-database-gorm-models.md](06-database-gorm-models.md)
   - Amaç: Hesaplama geçmişi, subnet detayları ve ileride favori kayıtları için kalıcı modelleri tasarlamak.

6. Vue frontend
   - Dosya: [05-frontend-vue.md](05-frontend-vue.md)
   - Amaç: Referans ekrandaki sade hesaplama akışını modern, okunabilir ve kullanıcı dostu bir Vue arayüzüne taşımak.

7. Test ve doğrulama
   - Dosya: [07-testing-and-validation.md](07-testing-and-validation.md)
   - Amaç: Referans çıktılarla algoritma, API ve UI davranışlarını doğrulamak.

8. Ürün geliştirme vizyonu
   - Dosya: [08-product-enhancements.md](08-product-enhancements.md)
   - Amaç: Referans aracı daha kullanışlı, kapsamlı ve öğretici hale getirecek ileri özellikleri planlamak.

## Önerilen repo yapısı

```text
.
+-- backend/
|   +-- cmd/api/
|   +-- internal/
|   |   +-- domain/subnet/
|   |   +-- service/
|   |   +-- transport/http/
|   |   +-- repository/
|   |   +-- database/
|   +-- go.mod
+-- frontend/
|   +-- src/
|   |   +-- components/
|   |   +-- views/
|   |   +-- services/
|   |   +-- stores/
|   +-- package.json
+-- docs/
```

## İlk sprint kapsamı

- IPv4 hesaplama çekirdeği
- CIDR ve dotted decimal netmask input desteği
- Address, netmask, wildcard, network, broadcast, host range ve hosts/net çıktıları
- `/api/v1/ip-calculations` endpoint'i
- Vue tarafında tek hesaplama formu ve sonuç paneli
- Temel kopyalama butonları
- Basit frontend validasyonları
- Temel birim testleri

## İkinci sprint kapsamı

- İkinci netmask ile subnet listesi
- Hesaplama geçmişinin GORM ile kaydedilmesi
- Frontend geçmiş ekranı
- Daha güçlü validasyon mesajları
- Binary gösterimlerde network/host ayrımı
- Subnet tablosunda kopyalama ve satır detayları
- Paylaşılabilir query string desteği

## Üçüncü sprint kapsamı

- Export veya kopyalama özellikleri
- Favori hesaplamalar
- Supernet senaryoları
- Görsel subnet haritası
- Eğitim modu
- Host ihtiyacına göre CIDR önerici

## Dördüncü sprint kapsamı

- Karşılaştırma modu
- CSV, JSON ve TXT export
- API-first kullanım dokümantasyonu
- IPv6 araştırma ve ayrı teknik tasarım

## Temel kararlar

- Hesaplama algoritması saf Go fonksiyonları olarak yazılacak.
- GORM sadece kalıcı veri ihtiyacı olan alanlarda kullanılacak.
- API response'ları frontend'in doğrudan render edebileceği şekilde açık ve kararlı olacak.
- Vue tarafında ilk ekran doğrudan hesaplama deneyimi olacak; landing page yapılmayacak.
- Referans ekrandaki öğretici binary gösterim korunacak, fakat modern UI ile daha okunabilir hale getirilecek.
- Ürün sadece hesap makinesi değil, küçük bir network planlama aracı gibi tasarlanacak.
- İleri özellikler domain motorunu karmaşıklaştırmadan service/API katmanında büyütülecek.

## Bitirme kriterleri

- Referans örnek `192.168.0.1/24` için beklenen network, broadcast, host aralığı ve wildcard doğru dönmeli.
- `192.168.0.1/24` ile ikinci maske `/26` girildiğinde 4 subnet üretilmeli.
- Backend testleri hesaplama motorunu veritabanı olmadan çalıştırabilmeli.
- Vue ekranı geçersiz IP, geçersiz maske ve boş input durumlarını kullanıcıya açık göstermeli.
- Hesaplama geçmişi açılırsa GORM migration ve repository testleri hazır olmalı.
