# Frontend Yapısı - Vue

Bu dosya Vue arayüzünün modüllerini ve ekran davranışlarını tanımlar.

## Amaç

Referans ekrandaki subnet hesaplama deneyimini modern, okunabilir ve hızlı bir arayüze taşımak.

İlk ekran doğrudan hesaplama aracı olmalıdır. Landing page veya pazarlama ekranı yapılmaz.

## Önerilen teknoloji

- Vue 3
- Vite
- TypeScript
- Pinia veya Vue composable tabanlı local state
- Axios veya native fetch wrapper
- Vitest

## Önerilen klasör yapısı

```text
frontend/src/
+-- components/
|   +-- CalculatorForm.vue
|   +-- ResultSummary.vue
|   +-- BinaryLine.vue
|   +-- SubnetTable.vue
|   +-- HistoryPanel.vue
|   +-- SubnetMap.vue
|   +-- EducationPanel.vue
|   +-- HostPlanner.vue
|   +-- ComparePlans.vue
|   +-- ExportActions.vue
+-- services/
|   +-- ipCalculationApi.ts
+-- stores/
|   +-- calculationStore.ts
+-- types/
|   +-- ipCalculation.ts
+-- views/
|   +-- CalculatorView.vue
+-- router/
```

## Ana ekran

Ana ekran şu alanları içermelidir:

- Address input
- Netmask input
- Opsiyonel second netmask input
- Hesapla butonu
- Temizle butonu
- Sonuç paneli
- Subnet tablosu
- Geçmiş paneli
- Görsel subnet haritası
- Eğitim modu paneli
- Host ihtiyacına göre öneri alanı

## Form davranışı

Kullanıcı deneyimi:

- Enter ile hesaplama yapılabilmeli.
- Boş IP veya maskede buton pasif olabilir.
- Backend hataları form alanlarıyla ilişkilendirilmeli.
- Son başarılı hesaplama sonuçları yeni hesaplama sırasında ani kaybolmamalı; loading state gösterilmeli.
- `secondaryMask` boşsa subnet tablosu gizli kalmalı.
- Canlı önizleme aktifse input değişiminde debounce ile hesaplama yapılmalı.
- Query string ile gelen `ip`, `mask`, `secondary` değerleri formu otomatik doldurmalı.

## Sonuç paneli

Gösterilecek satırlar:

- Address
- Netmask
- Wildcard
- Network
- Broadcast
- HostMin
- HostMax
- Hosts/Net
- Class
- Private Internet

Her satırda mümkünse decimal değer ve binary değer birlikte gösterilir.

## BinaryLine komponenti

Binary gösterim referans ekrandaki eğitim değerini korur.

Davranış:

- 4 okteti ayrılmış göster.
- Network bitleri ve host bitleri farklı stillerle göster.
- Mobilde yatay taşma yerine kaydırılabilir kod satırı kullanılabilir.
- Uzun binary metinleri kart taşırmamalı.

## SubnetTable komponenti

Kolonlar:

- Network
- Broadcast
- HostMin
- HostMax
- Hosts/Net

Davranış:

- 1024 satıra kadar tablo gösterilebilir.
- Daha büyük sonuçlarda backend zaten limit hatası döner.
- Mobilde tablo yatay kaydırılır.
- Her network değeri kopyalanabilir olabilir.

## SubnetMap komponenti

Subnetleri görsel bloklar halinde gösterir.

Davranış:

- Ana network tek blok olarak görünür.
- Subnetler oranlarına göre alt bloklara ayrılır.
- Çok fazla subnet varsa sadece özet görünüm gösterilir.
- Seçilen subnet tablo satırıyla senkron çalışır.

## EducationPanel komponenti

Hesaplamanın nasıl yapıldığını adım adım anlatır.

Bölümler:

- Network hesabı
- Broadcast hesabı
- Wildcard mask açıklaması
- Binary network/host ayrımı
- Subnet bitleri açıklaması

Bu panel varsayılan olarak kapalı olabilir.

## HostPlanner komponenti

Kullanıcı gerekli host sayısını girer ve sistem en uygun CIDR'i önerir.

Gösterilecek değerler:

- Önerilen prefix
- Netmask
- Usable host sayısı
- Boşa kalan host sayısı
- Ana network'e sığma durumu

## ComparePlans komponenti

İki subnet planını yan yana karşılaştırır.

Gösterilecek metrikler:

- Subnet sayısı
- Subnet başına host
- Toplam usable host
- Plan avantajı özeti

## ExportActions komponenti

Sonuç panelinde veya history detayında kullanılır.

Komutlar:

- JSON indir
- CSV indir
- TXT indir
- Paylaşılabilir link kopyala
- Sonuç özeti kopyala

## HistoryPanel komponenti

İkinci sprintte devreye alınır.

Özellikler:

- Son hesaplamaları listele
- Geçmişten bir hesaplamayı tekrar aç
- Geçmiş kaydını sil

## State yönetimi

Önerilen store state:

```ts
type CalculationState = {
  form: {
    address: string
    mask: string
    secondaryMask: string
  }
  result: CalculationResponse | null
  history: CalculationHistoryItem[]
  loading: boolean
  error: ApiError | null
  livePreviewEnabled: boolean
  selectedSubnetIndex: number | null
}
```

## API service

`ipCalculationApi.ts` sadece HTTP işlerini yapar.

Fonksiyonlar:

- `calculateIp(input)`
- `listCalculations(params)`
- `getCalculation(id)`
- `deleteCalculation(id)`
- `suggestPlan(input)`
- `comparePlans(input)`
- `exportCalculation(id, format)`

## Tasarım yönü

Bu araç teknik kullanıcıya yönelik olduğu için arayüz sade, yoğun ama okunabilir olmalıdır.

Tasarım prensipleri:

- Form ve sonuç aynı ilk görünümde olmalı.
- Gereksiz hero veya pazarlama metni olmamalı.
- Teknik değerler hizalı ve taranabilir olmalı.
- Hata mesajları kısa ve alan odaklı olmalı.
- Kopyalama, temizleme ve hesaplama gibi komutlarda ikonlu butonlar kullanılabilir.
- Teknik yoğunluk arttığında bölümler tab veya açılır panel olarak ayrılmalıdır.
- Görsel subnet haritası tabloyu desteklemeli, tablonun yerine geçmemelidir.

## Frontend kabul kriterleri

- Kullanıcı `192.168.0.1`, `24`, `26` girip sonucu görebilmeli.
- Backend hata response'u kullanıcıya düzgün gösterilmeli.
- Binary satırları mobil ve desktop görünümde taşmadan okunabilmeli.
- Subnet tablosu `/24 -> /26` örneğinde 4 satır göstermeli.
- Loading ve error state'leri açık olmalı.
- Paylaşılabilir link formu otomatik doldurmalı.
- Host önerici 50 host için `/26` önermeli.
- Karşılaştırma modu `/25` ve `/26` planlarını yan yana gösterebilmeli.
