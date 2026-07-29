<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Neden "hedef başına hız" — asıl tespit riski toplam hız değil',
    detail: 'Bir IDS/güvenlik duvarı, "bir kaynaktan kısa sürede bir hedefe çok sayıda farklı port" örüntüsüne bakar (bizim kendi IDS Monitor panelimizin yaptığı kontrol tam olarak bu). Bu yüzden her hedef IP, diğerlerinden bağımsız olarak kendi belirlediğin hızda (port/saniye) taranır — o hedefin gördüğü trafik hep yavaş ve sıradan kalır. Aynı anda birden fazla hedefi paralel taradığımız için toplam hız yine de hedef sayısıyla çarpılarak artar.',
  },
  {
    term: 'Hız/gizlilik dengesi',
    detail: 'Düşük bir hız (ör. 2-5 port/sn) her hedefin tarama izini düşük tutar ama "Tüm Portlar" gibi geniş kapsamlarda saatler sürebilir — bu, gerçek stealth tarayıcıların (ör. Nmap\'in yavaş zamanlama şablonları) da kabul ettiği doğal bir bedeldir. Hızı artırmak süreyi kısaltır ama her hedefin görünürlüğünü de artırır. Panel, seçtiğin kapsam ve hıza göre kaba bir süre tahmini gösterir.',
  },
  {
    term: 'Sınırları Tespit Et',
    detail: 'Tahmine dayanan sabit varsayılanlar yerine, hedefe gerçekten birkaç deneme yapılıp ölçüm alınır: (1) gerçek gecikmeye (RTT) göre bir port yanıt bekleme süresi — sadece kesin (açık ya da reddedilmiş) yanıt veren denemeler ölçülür, bu yüzden gerçekten açık ama yavaş yanıt veren bir port asla "atlanmaz"; (2) hıza kademeli olarak yüklenip hedefin (ya da ağ yolunun) ne zaman zorlanmaya başladığı tespit edilip, ondan güvenli bir pay ile geri çekilerek azami hız önerilir. "Ayarlara Uygula" ile bu öneriler Gelişmiş Ayarlar\'a doldurulur — hiçbir şey kilitlenmez, dilersen elle değiştirebilirsin. Bu ölçüm süreci, taramanın kendisinden daha görünür/agresif bir test trafiği üretir — kısa (hedef başına birkaç on saniye) ama daha yüksek hızlara kadar kademeli çıkar.',
  },
  {
    term: 'Yurt İçi/Yurt Dışı otomatik tespiti ve ayrı bekleme süreleri',
    detail: 'Her hedef IP\'nin Türkiye\'ye mi (yurt içi) yoksa başka bir ülkeye mi (yurt dışı) ait olduğu otomatik tespit edilir — Türkiye\'ye tahsisli IP bloklarının statik bir listesine (kaynak: RIR delegation verisinden derlenen github.com/ipverse/rir-ip projesi, 2026-07-27 anlık görüntüsü) bakılır. Bu canlı/kesin bir GeoIP servisi DEĞİL — VPN/CDN arkasındaki ya da bu tarihten sonra tahsis edilmiş IP\'ler yanlış sınıflanabilir. "Gelişmiş Ayarlar"da yurt içi ve yurt dışı için ayrı port yanıt bekleme süresi (ms) ayarlanabilir: yurt içi hedeflerde RTT düşük olduğundan kısa bir süre (varsayılan 300ms) yeterli ve daha az eşzamanlı bağlantı (burst) gerektirir; yurt dışı hedeflerde RTT daha yüksek olabileceğinden daha uzun bir süre (varsayılan 800ms) gerekir — çok kısaltırsan gerçekten açık ama yavaş yanıt veren portlar yanlışlıkla "kapalı" görünebilir. Rapor tablosunda her hedefin hangi profille tarandığı "Konum" sütununda gösterilir.',
  },
  {
    term: 'Gelişmiş Ayarlar: Toplam Eşzamanlı İstek',
    detail: 'Hedef başına hız/burst sınırı (yukarıdaki notlar) sadece tek bir hedefin gördüğü trafiği düşük tutar — ama çok hedefli bir taramada (13+ IP), her hedef kendi başına birkaç bağlantıyı aynı anda açık tutabildiğinden, toplamda bu bilgisayarın (ya da SSH sunucusunun) açık tuttuğu bağlantı sayısı yükselir. Bu alan boş bırakıldığında, tüm iş genelinde aynı anda kaç bağlantının açık olabileceği, zaten ayarladığın hız ve hedef sayısına göre otomatik hesaplanır — ekstra bir yavaşlatma eklemez. Sadece kendi bilgisayarını/sunucunu korumak için elle daha düşük bir tavan koymak istersen bu alanı doldurmalısın; aksi halde (özellikle yüksek hızlarda) sabit düşük bir değer, ayarladığın hızdan bağımsız olarak taramayı gizlice yavaşlatabilir.',
  },
  {
    term: 'Gelişmiş Ayarlar: Filtreli Portlar İçin Tekrar Deneme',
    detail: 'Bir port yanıtsız/belirsiz (filtreli) çıkarsa — yani ne "açık" ne "kapalı" net değilse — bu ayar o portun otomatik olarak birkaç kez daha denenmesini sağlar. Kesin "açık" ya da "kapalı" (bağlantı reddedildi) sonuçlar hiçbir zaman tekrar denenmez. Varsayılan 0 (tekrar deneme yok); artırmak güvenilirliği artırır ama filtreli portlarda geçen süreyi de uzatır (her tekrar, port yanıt bekleme süresi kadar ek zaman ekler).',
  },
  {
    term: 'Özel port listesi/aralığı',
    detail: '"Bilinen Portlar" ve "Tüm Portlar" dışında, sadece ilgilendiğin portları da yazabilirsin: virgülle ayrılmış tekil portlar ("22,443,8080") ve/veya aralıklar ("1000-2000") — ikisi birlikte de kullanılabilir, ör. "22,80,443,1000-2000".',
  },
  {
    term: 'Sadece açık portlar raporlanır',
    detail: 'Kapalı/filtreli port sonuçları bellekte tutulmaz, sadece "open" bulunanlar rapora ve canlı akışa yansır — binlerce hedefte bile rapor okunabilir kalır.',
  },
  {
    term: 'Yerel vs Uzak Sunucu (SSH) vs Karma',
    detail: 'Yerel modda tarama bu bilgisayardan çıkar. Uzak Sunucu modunda, girdiğin SSH bilgileriyle bağlanılan sunucuda elle yazılmış sade bir bash script çalışır (bash\'in kendi /dev/tcp özelliğiyle, nmap/nc gerekmez) — trafik o sunucudan çıkar, rapor/deneyim birebir aynıdır. Karma modda ise ikisi aynı anda: yurt içi (Türkiye) olarak otomatik tespit edilen hedefler bu bilgisayardan, yurt dışı hedefler SSH sunucusundan taranır — böylece yurt dışına giden trafik şirketin kendi IP itibarını taşımaz, yurt içi trafik de gereksiz yere dışarı çıkmaz. İki taraf birbirinden bağımsız hızda ilerler ve ayrı ilerleme çubuklarıyla gösterilir; bitince tek bir birleşik raporda toplanır.',
  },
  {
    term: 'Kayıtlı Bağlantılar ve "Bağlantıyı Kur"',
    detail: '"Bağlantıyı Kur" tarama başlatmadan, sadece SSH sunucusuna bağlanıp kimlik doğrulamayı dener — sonucu anında gösterir. "Kaydet" ile bir bağlantıyı isim vererek saklayabilirsin; kaydedilen parola/özel anahtar sunucu tarafında AES-256 ile şifrelenmiş olarak saklanır ve hiçbir zaman tekrar tarayıcıya dönmez — bir profili seçtiğinde sadece host/port/kullanıcı adı/kimlik doğrulama yöntemi geri gelir, gerçek bağlantı backend içinde çözülür.',
  },
  {
    term: 'SSH host key doğrulaması yapılmıyor',
    detail: 'Yeni kurulan bir sunucunun henüz bilinen bir host key kaydı olmadığından, bağlantı host key\'i doğrulamadan kurulur. Bu yüzden SSH bilgilerini sadece kendi kontrolündeki bir sunucu için kullan.',
  },
  {
    term: 'Kimlik bilgileri saklanmaz',
    detail: 'SSH parolası/özel anahtarı hiçbir yerde diske veya log\'a yazılmaz, sadece o taramanın süresince bellekte tutulur.',
  },
  {
    term: 'Sadece yönetme/denetleme yetkin olan cihazlarda kullan',
    detail: 'Bu araç, senin/şirketinin zaten desteğini verdiği müşteri cihazlarını denetlemek için tasarlandı. Yetkin olmayan sistemlere karşı toplu port taraması yapmak için kullanılmamalıdır.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>Toplu Port Denetimi Notları</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
