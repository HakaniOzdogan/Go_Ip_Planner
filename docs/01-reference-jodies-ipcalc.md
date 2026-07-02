# Referans Analizi - jodies.de/ipcalc

Bu dosya, referans subnet hesaplama ekranında gözlenen davranışları ürün gereksinimine çevirir.

## Kaynak

- https://jodies.de/ipcalc
- https://jodies.de/ipcalc_cgi

## Ekrandaki ana inputlar

Referans form üç temel alan kullanır:

- Address: Host veya network adresi.
- Netmask: CIDR formatı (`24`, `/24`) veya dotted decimal formatı (`255.255.255.0`).
- Netmask for sub/supernet: İsteğe bağlı ikinci maske.

Referans davranışına göre boş netmask girilirse IP sınıfına göre varsayılan maske kullanılabilir. Bu davranış ilk sürümde opsiyonel tutulabilir; ilk sürümde netmask zorunlu yapmak daha temiz validasyon sağlar.

## Üretilen temel çıktılar

Tek IP ve netmask için şu değerler üretilir:

- Address
- Netmask
- Wildcard
- Network
- Broadcast
- HostMin
- HostMax
- Hosts/Net
- Class bilgisi
- Private Internet bilgisi
- Her satır için binary gösterim

## İkinci netmask davranışı

İkinci maske girildiğinde sistem ana network'ü yeni maskeye göre böler veya daha geniş bir ağ olarak ele alır.

Örnek:

- Input: `192.168.0.1`, ana maske `/24`, ikinci maske `/26`
- Beklenen: 4 adet `/26` subnet
- Her subnet için network, broadcast, HostMin, HostMax ve Hosts/Net gösterilir.
- Sonuç sonunda subnet sayısı ve toplam kullanılabilir host sayısı verilir.

## Eğitim odaklı binary gösterim

Referans ekranın ayırt edici tarafı binary gösterimdir. Binary çıktıda network ve host bitleri görsel olarak ayrılır.

Bizim üründe bu davranış şu şekilde modellenmelidir:

- Her sonuç satırı decimal değer ve binary değer taşımalı.
- Binary değer segmentlere ayrılmış olarak dönebilmeli.
- Frontend, network bitleri ve host bitlerini farklı stillerle gösterebilmeli.
- Subnet listesinde ikinci maskenin eklediği yeni network bitleri ayrıca vurgulanabilir.

## Validasyon gereksinimleri

İlk sürümde desteklenecek geçerli inputlar:

- IPv4 dotted decimal: `192.168.0.1`
- CIDR prefix: `24` veya `/24`
- Dotted decimal netmask: `255.255.255.0`
- Ters netmask/wildcard input desteği daha sonra eklenebilir.

Hata mesajı gereken durumlar:

- Boş IP
- IPv4 formatı dışında IP
- Oktet değeri `0-255` aralığı dışında
- Netmask `0-32` aralığı dışında
- Dotted decimal netmask'in süreksiz bit içermesi
- İkinci maske ana maskeye eşitse gereksiz subnet hesaplama
- Çok büyük subnet listesi üretilecekse limit aşımı

## İlk sürümde alınacak kapsam

Alınacaklar:

- IPv4 temel hesaplama
- CIDR ve dotted decimal netmask
- Wildcard
- Private network tespiti
- Class A/B/C/D/E bilgisi
- Binary gösterim
- İkinci maske ile subnet listesi

Ertelenecekler:

- IPv6
- CLI uyumluluğu
- Deaggregation
- Ters netmask input
- Varsayılan classful maskenin otomatik seçilmesi

## Kabul örnekleri

`192.168.0.1/24` için:

- Network: `192.168.0.0/24`
- Broadcast: `192.168.0.255`
- HostMin: `192.168.0.1`
- HostMax: `192.168.0.254`
- Hosts/Net: `254`
- Wildcard: `0.0.0.255`
- Private: `true`

`192.168.0.1/24` ve ikinci maske `/26` için:

- Subnet sayısı: `4`
- Subnetler:
  - `192.168.0.0/26`
  - `192.168.0.64/26`
  - `192.168.0.128/26`
  - `192.168.0.192/26`
