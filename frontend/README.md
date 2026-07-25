# Subnet Workbench Frontend

Go backend'i için yazılmış Vue 3 + Vite arayüzü.

## Çalıştırma

```text
cd frontend
npm install
npm run dev
```

Varsayılan adres:

```text
http://127.0.0.1:5173
```

Dev sunucusu `/api` ve `/healthz` isteklerini backend'e proxy'ler; hedef `.env.development` içindeki `VITE_API_PROXY_TARGET` ile belirlenir (varsayılan `http://localhost:8080`) — backend'i farklı bir portta çalıştırıyorsan bunu güncelle. Prod build'de backend'e doğrudan gitmek istersen `VITE_API_BASE_URL`'i ayarlayabilirsin (boşsa istekler frontend'in kendi origin'ine göreli gider).

## Build

```text
npm run build
```

## Sekmeler (paneller)

- **Subnet Calculator** — hesaplama formu, sonuç özeti, subnet haritası/tablosu, geçmiş, host planner, plan karşılaştırma, dışa aktarma
- **Port Checker** — tek/toplu port kontrolü, yaygın portlar referans tablosu
- **Network Scanner** — CIDR/aralık tarama, canlı ilerleme
- **SSL Checker** — TLS sertifika bilgisi
- **DNS Checker** — DNS kaydı + coğrafi yayılım haritası
- **WHOIS Checker** — IANA→registry→registrar zinciri
- **Packet Capture** — Wireshark tarzı canlı paket yakalama
- **Packet Sender** — elle oluşturulmuş paket gönderme
- **Mail Sender** — adım adım onaylı SMTP istemcisi (oturum tabanlı sihirbaz)
- **Mail Receiver** — yerel SMTP alıcısı, adres bilgisi, Windows Güvenlik Duvarı yönetimi, liste/konuşma görünümü
- **IDS Monitor** — canlı saldırı tespiti (port taraması, SYN/ICMP flood, ARP spoofing şüphesi)
- **Toplu Port Denetimi** — çoklu müşteri cihazına karşı gruplu senkron port taraması, Yerel/SSH kaynak seçimi, bayi/müşteri/cihaz kırılımlı rapor + CSV

Her sekme kendi `*.vue` bileşeninde (`src/components/`), kendi tip tanımlarıyla (`src/types/`) ve kendi API istemcisiyle (`src/services/`) yaşıyor; sekmeler arası geçiş `v-show` ile yapılıyor, böylece arka planda çalışan bir yakalama/tarama sekme değiştirince durmuyor.
