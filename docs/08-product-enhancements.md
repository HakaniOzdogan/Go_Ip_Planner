# Ürün Geliştirme Vizyonu

Bu dosya, referans IP hesaplama ekranını daha iyi, daha kullanışlı ve daha kapsamlı hale getirecek özellikleri tanımlar.

## Ürün konumu

Hedef sadece `jodies.de/ipcalc` benzeri bir hesap makinesi yapmak değildir. Hedef, teknik kullanıcıların subnet planlama, öğrenme, karşılaştırma ve kayıt tutma işlerini tek ekranda yapabildiği modern bir network planlama aracı oluşturmaktır.

## 1. Modern hesaplama ekranı

İlk ekranda kullanıcı doğrudan araca gelmelidir.

Özellikler:

- IP input
- CIDR input
- Dotted decimal netmask input desteği
- İkinci netmask input
- Örnek değer butonları
- Temizle butonu
- Kopyala butonları
- Sonuçları düzenli, taranabilir panel halinde gösterme

Kabul kriterleri:

- Kullanıcı `192.168.0.1`, `24`, `26` girerek tek işlemde temel sonucu ve subnet listesini görür.
- Kullanıcı herhangi bir önemli sonucu tek tıkla kopyalayabilir.

## 2. Canlı önizleme

Kullanıcı IP veya maskeyi yazarken sonuç otomatik güncellenebilir.

Yaklaşım:

- Frontend kısa debounce ile backend'e hesaplama isteği atar.
- Boş veya bariz geçersiz inputlarda backend çağrısı yapılmaz.
- Son başarılı sonuç yeni sonuç gelene kadar ekranda kalır.

Kabul kriterleri:

- Kullanıcı input değiştirince kısa süre içinde sonuç yenilenir.
- Hatalı inputta kullanıcı alan bazlı uyarı görür.

## 3. Subnet görselleştirme

Subnet bölme işlemi tablo yanında görsel bloklarla da anlatılmalıdır.

Özellikler:

- Ana network tek bir yatay blok olarak gösterilir.
- Alt subnetler bu blok içinde oranlarına göre bölünür.
- Network, broadcast ve usable host aralığı ayrı renk/etiketlerle gösterilir.
- Çok fazla subnet varsa görsel özet moduna geçilir.

Kabul kriterleri:

- `/24 -> /26` senaryosunda 4 eşit subnet görsel olarak ayrılır.
- Kullanıcı bir subnet bloğuna tıklayınca detaylarını görür.

## 4. Eğitim modu

Referans sitenin öğretici binary yaklaşımı korunmalı ve genişletilmelidir.

Özellikler:

- Network hesabı adım adım gösterilir.
- Broadcast hesabı adım adım gösterilir.
- Wildcard mask açıklanır.
- Binary satırlarında network bitleri, subnet bitleri ve host bitleri ayrılır.

Kabul kriterleri:

- Kullanıcı "nasıl hesaplandı?" bölümünü açınca işlem adımlarını görebilir.
- Eğitim modu kapalıyken ana ekran sade kalır.

## 5. Host ihtiyacına göre CIDR önerici

Kullanıcı "bana en az kaç host lazım?" bilgisini girerek uygun subnet önerisi alabilir.

Örnekler:

- 50 host için `/26`
- 100 host için `/25`
- 500 host için `/23`

Kabul kriterleri:

- Kullanıcı host ihtiyacı girince en küçük uygun CIDR önerilir.
- Öneri, usable host sayısı ve boşa kalan host sayısını gösterir.

## 6. Karşılaştırma modu

Kullanıcı iki farklı subnet planını yan yana karşılaştırabilir.

Örnek:

- Plan A: `192.168.0.0/24 -> /25`
- Plan B: `192.168.0.0/24 -> /26`

Gösterilecek farklar:

- Subnet sayısı
- Subnet başına usable host
- Toplam usable host
- Kullanım esnekliği

Kabul kriterleri:

- İki plan aynı ekranda karşılaştırılır.
- Farklar tablo halinde net görünür.

## 7. Geçmiş, favoriler ve kayıtlar

GORM ile hesaplama geçmişi saklanmalıdır.

Özellikler:

- Son hesaplamalar
- Favoriye alma
- Favori açıklaması
- Geçmişten tekrar hesaplama
- Geçmiş kaydını silme

Kabul kriterleri:

- Başarılı hesaplama history aktifse kaydedilir.
- Kullanıcı favori işaretlediği hesabı ayrı listede görür.

## 8. Export ve paylaşım

Kullanıcı sonucu dışarı aktarabilmelidir.

Formatlar:

- CSV
- JSON
- TXT

Paylaşım:

- Query string ile tekrar açılabilir hesaplama linki
- Örnek: `/calculate?ip=192.168.0.1&mask=24&secondary=26`

Kabul kriterleri:

- Kullanıcı sonuçları CSV veya JSON olarak indirebilir.
- Paylaşılan link açıldığında form otomatik dolar ve hesaplama çalışır.

## 9. API-first kullanım

Backend sadece Vue arayüzüne değil, dış sistemlere de kullanılabilir bir hesaplama API'si sunmalıdır.

Özellikler:

- Açık endpoint kontratı
- Standart hata kodları
- Deterministic response
- Rate limit hazırlığı

Kabul kriterleri:

- API dokümanı tek başına kullanılarak hesaplama isteği atılabilir.
- Aynı input her zaman aynı hesaplama sonucunu döndürür.

## 10. IPv6 araştırma fazı

IPv6 ilk sürüm kapsamına alınmamalıdır; ayrı bir teknik tasarım gerektirir.

Araştırılacak konular:

- IPv6 prefix hesaplama
- Broadcast kavramının IPv6'da olmaması
- Kullanıcı arayüzünde IPv4/IPv6 ayrımı
- API response modelinde ortak alanlar

Kabul kriterleri:

- IPv6 için ayrı tasarım dokümanı hazırlanır.
- IPv4 domain motoru bozulmadan IPv6 desteği eklenebilir hale getirilir.

## Önceliklendirme

Önerilen sıra:

1. Modern hesaplama ekranı
2. Subnet listesi ve kopyalama
3. Geçmiş kayıtları
4. Canlı önizleme
5. Subnet görselleştirme
6. Eğitim modu
7. Host ihtiyacına göre önerici
8. Export ve paylaşım
9. Karşılaştırma modu
10. IPv6 araştırma
