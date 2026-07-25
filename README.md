# Subnet Workbench

IP/subnet hesaplama ve ağ tanılama/güvenlik araçlarını tek bir arayüzde toplayan, Go + Vue ile yazılmış bir web uygulaması.

Bir IP adresi ve mask girip saniyeler içinde ağ bilgilerini (netmask, wildcard, broadcast, kullanılabilir host aralığı) görebilir, bir sunucudaki portların açık/kapalı/filtreli olduğunu kontrol edebilir, ağını tarayabilir, ham SMTP/paket trafiğiyle uğraşabilir ve ağ trafiğinde saldırı belirtilerini canlı izleyebilirsin.

Projenin belirleyici ilkesi: **hazır protokol kütüphaneleri kullanılmaz.** SMTP, WHOIS, DNS, port tarama gibi tüm ağ protokolleri `net`/`bufio` ile elle yazılmıştır — `net/smtp`, üçüncü parti bir WHOIS/DNS kütüphanesi yoktur. Gerçekten elle yazılamayacak kadar karmaşık ve güvenlik açısından riskli olan iki nokta (paket yakalama ve SSH şifreleme katmanı) için bilinçli bir istisna yapılıp sırasıyla `gopacket`/Npcap ve `golang.org/x/crypto/ssh` kullanılmıştır.

## Ekran görüntüleri

**Subnet Calculator** — bir IP/prefix girildiğinde ağ bilgilerini anında hesaplar; yanındaki "Subnetting Notes" paneli CIDR, netmask/wildcard ve özel IP aralıkları gibi kavramları kısaca hatırlatır.

![Subnet Calculator](docs/screenshots/calculator-tab.png)

**Port Checker** — bir host/IP üzerinde tek bir portu kontrol edebilir veya yaygın portları toplu taratabilir; sonuçlar "open / closed / filtered" olarak etiketlenir.

![Port Checker](docs/screenshots/port-checker-tab.png)

**Common Ports Reference** — HTTP, SSH, RDP, MySQL gibi yaygın portları kategoriye göre filtreleyip arayabileceğin bir referans tablosu.

![Common Ports Reference](docs/screenshots/common-ports-reference.png)

**Packet Capture** — Wireshark benzeri, seçtiğin ağ arayüzündeki trafiği canlı yakalayıp protokol/adres/port bilgisiyle listeler, ham hex/ASCII dökümü gösterir.

![Packet Capture](docs/screenshots/packet-capture-tab.png)

**Mail Receiver** — kendi bilgisayarında bir SMTP alıcısı açıp gelen mailleri canlı gösterir; yerel adres bilgisi ve panelden yönetilebilen Windows Güvenlik Duvarı kuralı ekleme/kaldırma içerir.

![Mail Receiver](docs/screenshots/mail-receiver-tab.png)

**IDS Monitor** — seçilen ağ arayüzündeki trafiği izleyip port taraması, SYN/ICMP flood ve ARP sahtekarlığı gibi saldırı belirtilerini canlı tespit eder.

![IDS Monitor](docs/screenshots/ids-monitor-tab.png)

**Toplu Port Denetimi** — çoklu müşteri cihazına (JSON liste ya da "+" ile elle girilen cihaz/IP'ler) karşı, gruplar hâlinde senkron bir motorla port taraması yapar; yerelden ya da SSH ile bağlanılan uzak bir sunucudan çalıştırılabilir.

![Toplu Port Denetimi](docs/screenshots/bulk-port-audit-tab.png)

## Özellikler

**Subnet & planlama**
- **Subnet hesaplama**: adres, netmask, wildcard, network/broadcast, kullanılabilir host aralığı ve alt ağlara bölünmüş subnet listesi
- **Host Planner**: istenen host sayısına göre en uygun prefix'i önerir
- **Geçmiş (History)**: yapılan hesaplamalar veritabanında saklanır, sayfalanarak geri çağrılabilir, JSON/CSV/TXT olarak dışa aktarılabilir
- **Plan karşılaştırma**: iki farklı mask seçeneğini yan yana kıyaslar

**Port & ağ tarama**
- **Port Checker**: tek port kontrolü, toplu tarama, yaygın portlar referans tablosu
- **Network Scanner**: bir CIDR/aralık içindeki canlı host'ları (ARP + TCP/ping probe) ve üzerlerindeki açık portları canlı ilerleme akışıyla tarar
- **Toplu Port Denetimi**: bayi/müşteri/cihaz bilgisiyle etiketlenmiş çoklu IP'ye karşı, "Bilinen Portlar" / "Tüm Portlar (1-65535)" / özel port listesi-aralığı seçenekleriyle, gruplar hâlinde senkron bir motorla tarama yapar; **Yerel** ya da SSH ile bağlanılan **Uzak Sunucu** kaynağından çalıştırılabilir; sonuç bayi→müşteri→cihaz kırılımlı bir rapor ve CSV çıktısı olarak sunulur

**Protokol araçları (hepsi elle yazılmış istemci/sunucu mantığıyla)**
- **SSL Checker**: bir host'un TLS sertifikasının geçerlilik/zincir bilgilerini gösterir
- **DNS Checker**: bir domain'in DNS kaydını, farklı coğrafi bölgelerdeki bağımsız çözücüler üzerinden yayılım (propagation) durumuyla birlikte gösterir
- **WHOIS Checker**: IANA → registry → registrar zincirini takip eden ham bir WHOIS istemcisi
- **Mail Sender**: bir SMTP sunucusuna karşı, her aşamayı (EHLO/HELO, AUTH, MAIL FROM, RCPT TO, DATA) kullanıcının kendisinin onayladıkça ilerlediği, oturum tabanlı bir SMTP istemcisi
- **Mail Receiver**: kendi bilgisayarında bir port açıp gelen SMTP bağlantılarını/mailleri kabul eden, sohbet ekranı gibi gösterebilen bir alıcı; yerel adres bilgisi ve panelden Windows Güvenlik Duvarı kuralı yönetimi içerir
- **Packet Capture**: Wireshark tarzı canlı paket yakalama (TCP/UDP/DNS/ICMP/ARP çözümleme, akış takibi, ham hex/ASCII döküm)
- **Packet Sender**: elle oluşturulmuş TCP/UDP/ICMP paketleri gönderip yanıtı dinler

**Güvenlik izleme**
- **IDS Monitor**: seçilen ağ arayüzündeki trafiği pencereli sayaçlarla analiz edip Port Taraması, SYN Flood, ICMP Flood ve ARP Spoofing şüphesi kategorilerinde canlı alarm üretir (sezgisel/eşik tabanlı bir araçtır, Snort/Suricata'nın yerini tutmaz)

## Hızlı başlangıç

```bash
# Backend (Go)
cd backend
go mod download
go run ./cmd/api

# Frontend (Vue + Vite) — ayrı bir terminalde
cd frontend
npm install
npm run dev
```

Uygulama varsayılan olarak `http://127.0.0.1:5173` adresinde açılır (backend `:8080`'de çalışır). Kurulum, ortam değişkenleri ve tam API listesi için [backend/README.md](backend/README.md) ve [frontend/README.md](frontend/README.md) dosyalarına bakabilirsin.

**Not — bazı özellikler için yönetici (Administrator) yetkisi gerekir:** Windows Güvenlik Duvarı kuralı ekleme/kaldırma her zaman admin ister; Packet Capture/IDS Monitor'ün Npcap erişimi kurulum seçeneklerine göre değişebilir. Backend'i yönetici olarak başlatman gerekirse, ilgili panel bunu net bir hata mesajıyla belirtir.

## Teknoloji

Go (backend, GORM ile SQLite, `gopacket`/Npcap ile paket yakalama, `golang.org/x/crypto/ssh` ile uzak sunucu taraması) + Vue 3 / TypeScript (frontend, Vite). Derinlemesine mimari ve tasarım kararları için [docs/](docs/) klasörüne bakabilirsin.
