<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Neden "tek port, sırayla" değil de "grup hâlinde senkron"',
    detail: 'Gerçekten tek bir portu tüm hedeflere denedikten sonra sıradaki porta geçmek, çoğu port kapalı/filtreliyse (production sunucularda beklenen durum) 65535 port için 30+ saat sürer. Bunun yerine her turda bir grup port (varsayılan 200) aynı anda tüm hedeflere denenir — "herkese eşit anda, dengeli yük" mantığı korunur, ama süre dakikalara iner.',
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
    term: 'Yerel vs Uzak Sunucu (SSH)',
    detail: 'Yerel modda tarama bu bilgisayardan çıkar. Uzak Sunucu modunda, girdiğin SSH bilgileriyle bağlanılan sunucuda elle yazılmış sade bir bash script çalışır (bash\'in kendi /dev/tcp özelliğiyle, nmap/nc gerekmez) — trafik o sunucudan çıkar, rapor/deneyim birebir aynıdır.',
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
