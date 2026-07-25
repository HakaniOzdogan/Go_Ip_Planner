# Go IP Calculator Backend

Subnet Workbench için Go API — IP hesaplama, DB'ye kayıtlı geçmiş, ve tamamı elle yazılmış ağ/protokol araçları (port tarama, SMTP, WHOIS, DNS, paket yakalama/gönderme, IDS, SSH ile uzak tarama).

## Çalıştırma

```text
cd backend
go mod download
go run ./cmd/api
```

Varsayılan adres:

```text
http://localhost:8080
```

Port `8080` zaten kullanılıyorsa:

```text
HTTP_PORT=18080 go run ./cmd/api
```

**Yönetici (Administrator) yetkisi gerektiren durumlar:**
- `POST /api/v1/firewall/open` ve `/close` — gerçek bir Windows Güvenlik Duvarı kuralı ekler/kaldırır (`netsh advfirewall`), her zaman admin ister.
- Packet Capture / IDS Monitor'ün kullandığı Npcap erişimi, Npcap kurulum seçeneklerine bağlı olarak admin isteyebilir.

Admin gerektiren bir işlem normal kullanıcıyla denenirse, backend'i "Yönetici olarak çalıştır" ile yeniden başlatman gerekir — ilgili endpoint bunu açık bir hata koduyla (`FIREWALL_COMMAND_FAILED`, `CAPTURE_FAILED` vb.) bildirir.

## Endpoint'ler

### Subnet hesaplama & planlama
- `GET /healthz`
- `POST /api/v1/ip-calculations`
- `GET /api/v1/ip-calculations`
- `GET /api/v1/ip-calculations/{id}`
- `PATCH /api/v1/ip-calculations/{id}`
- `DELETE /api/v1/ip-calculations/{id}`
- `GET /api/v1/ip-calculations/{id}/export?format=json|csv|txt`
- `POST /api/v1/ip-plans/suggest`
- `POST /api/v1/ip-plans/compare`

### Port & ağ tarama
- `POST /api/v1/port-check` — tek port
- `POST /api/v1/port-scan` — çoklu port
- `POST /api/v1/network-scan` — CIDR/aralık tarama (tek seferlik sonuç)
- `GET /api/v1/network-scan/stream` — aynısı, SSE ile canlı ilerleme
- `POST /api/v1/bulk-audit/jobs` — toplu port denetimi işi oluşturur (cihaz listesi + port modu + tarama kaynağı gövdede), `{jobId, targetCount, portsTotal}` döner
- `GET /api/v1/bulk-audit/jobs/{id}/stream` — SSE; bağlanmak taramayı fiilen başlatır (Yerel ya da SSH ile Uzak Sunucu), bağlantıyı kesmek durdurur

### SSL / DNS / WHOIS
- `POST /api/v1/ssl-check`
- `POST /api/v1/dns-check`
- `POST /api/v1/whois`

### Mail Sender (oturum tabanlı SMTP istemcisi)
- `POST /api/v1/mail-send/sessions` — bağlanır, karşılamayı okur, `sessionId` döner
- `POST /api/v1/mail-send/sessions/{id}/advance` — oturumun beklediği tek adımı (EHLO/AUTH/MAIL_FROM/RCPT_TO/DATA/ABORT) yürütür

### Mail Receiver
- `GET /api/v1/mail-receiver/stream?port=` — SSE; bağlanmak o portta dinlemeyi başlatır, kesmek durdurur
- `GET /api/v1/mail-receiver/address-info` — yerel hostname + IPv4 adresleri

### Windows Güvenlik Duvarı (Mail Receiver ile ilişkili, admin gerektirir)
- `POST /api/v1/firewall/open` — `{port}`
- `POST /api/v1/firewall/close` — `{port}`
- `GET /api/v1/firewall/status?port=`

### IDS Monitor
- `GET /api/v1/ids/stream?interface=` — SSE; bağlanmak seçilen arayüzde izlemeyi başlatır

### Packet Capture / Packet Sender
- `GET /api/v1/packet-capture/interfaces`
- `GET /api/v1/packet-capture/activity` — arayüz listesi için canlı paket-hızı örneklemesi (SSE)
- `GET /api/v1/packet-capture/stream?interface=&filter=` — SSE
- `GET /api/v1/packet-sender/send?interface=&protocol=&dstIp=&dstPort=...` — SSE, paketi gönderir ve yanıtı dinler

## Örnek istek

```json
{
  "address": "192.168.0.1",
  "mask": "24",
  "secondaryMask": "26",
  "saveHistory": true
}
```

## Ortam değişkenleri

```text
HTTP_PORT=8080
DATABASE_DRIVER=sqlite
DATABASE_DSN=ipcalc.db
CORS_ALLOWED_ORIGINS=http://localhost:5173
CALCULATION_HISTORY_ENABLED=true
MAX_SUBNET_RESULTS=1024
```

## Bağımlılıklar

- `gorm.io/gorm` + `github.com/glebarez/sqlite` — geçmiş kayıtları için veritabanı
- `github.com/google/gopacket` (+ Npcap) — Packet Capture/Sender ve IDS Monitor'ün ham paket yakalaması
- `golang.org/x/crypto/ssh` — Toplu Port Denetimi'nin "Uzak Sunucu (SSH)" tarama kaynağı

Bunların dışındaki her protokol (SMTP, WHOIS, DNS, port tarama, HTTP) `net`/`bufio` ile elle yazılmıştır — ayrı bir protokol kütüphanesi kullanılmaz.
