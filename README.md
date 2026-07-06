# Subnet Workbench

IP/subnet hesaplama ve temel ağ tanılama araçlarını tek bir arayüzde toplayan, Go + Vue ile yazılmış bir web uygulaması.

Bir IP adresi ve mask girip saniyeler içinde ağ bilgilerini (netmask, wildcard, broadcast, kullanılabilir host aralığı) görebilir, geçmiş hesaplamalarına geri dönebilir ve bir sunucudaki portların açık/kapalı/filtreli olduğunu kontrol edebilirsin.

## Ekran görüntüleri

**Subnet Calculator** — bir IP/prefix girildiğinde ağ bilgilerini anında hesaplar; yanındaki "Subnetting Notes" paneli CIDR, netmask/wildcard ve özel IP aralıkları gibi kavramları kısaca hatırlatır.

![Subnet Calculator](docs/screenshots/calculator-tab.png)

**Port Checker** — bir host/IP üzerinde tek bir portu kontrol edebilir veya yaygın portları toplu taratabilir; sonuçlar "open / closed / filtered" olarak etiketlenir.

![Port Checker](docs/screenshots/port-checker-tab.png)

**Common Ports Reference** — HTTP, SSH, RDP, MySQL gibi yaygın portları kategoriye göre filtreleyip arayabileceğin bir referans tablosu.

![Common Ports Reference](docs/screenshots/common-ports-reference.png)

## Özellikler

- **Subnet hesaplama**: adres, netmask, wildcard, network/broadcast, kullanılabilir host aralığı ve alt ağlara bölünmüş subnet listesi
- **Host Planner**: istenen host sayısına göre en uygun prefix'i önerir
- **Geçmiş (History)**: yapılan hesaplamalar kaydedilir, sayfalanarak geri çağrılabilir
- **Plan karşılaştırma**: iki farklı mask seçeneğini yan yana kıyaslar
- **Port Checker**: tek port kontrolü, toplu tarama, favori portlar ("My Ports"), sonuç filtreleme
- **Common Ports Reference**: kategorilere ayrılmış, aranabilir yaygın port tablosu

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

Uygulama varsayılan olarak `http://127.0.0.1:5173` adresinde açılır (backend `:8080`'de çalışır). Kurulum ve yapılandırma detayları için [backend/README.md](backend/README.md) ve [frontend/README.md](frontend/README.md) dosyalarına bakabilirsin.

## Teknoloji

Go (backend, GORM ile SQLite) + Vue 3 / TypeScript (frontend, Vite). Derinlemesine mimari ve tasarım kararları için [docs/](docs/) klasörüne bakabilirsin.
