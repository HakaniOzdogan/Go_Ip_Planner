<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Port Taraması',
    detail: 'Bir kaynak IP, kısa bir sürede (10 saniye) çok sayıda farklı porta tek seferlik bağlantı denemesi (SYN, ACK olmadan) yaparsa alarm üretilir — Nmap gibi bir tarayıcının bıraktığı iz tam olarak bu.',
  },
  {
    term: 'SYN Flood',
    detail: 'Bir kaynak IP kısa bir sürede (5 saniye) olağan dışı sayıda SYN paketi gönderirse alarm üretilir — bir hizmet reddi (DoS) saldırısının klasik belirtisi.',
  },
  {
    term: 'ICMP Flood (Ping Flood)',
    detail: 'Bir kaynak IP kısa bir sürede (5 saniye) çok sayıda ICMP echo request ("ping") gönderirse alarm üretilir.',
  },
  {
    term: 'ARP Spoofing Şüphesi',
    detail: 'Daha önce belirli bir MAC adresine sahip görülen bir IP, aniden farklı bir MAC adresinden geliyormuş gibi görünürse alarm üretilir — ortadaki adam (MITM) saldırılarının tipik ilk adımı.',
  },
  {
    term: 'Bu bir sezgisel araç, gerçek bir IDS\'in yerini tutmaz',
    detail: 'Buradaki eşikler (10sn/15 port, 5sn/50 SYN gibi) sabit ve elle seçilmiş — Snort/Suricata gibi araçların kullandığı imza dili, protokol durum makineleri veya makine öğrenmesi tabanlı anomali tespiti yok. Yoğun, meşru trafik (ör. bir web sitesinin çok sayıda kaynağa aynı anda bağlanması) yanlış pozitif üretebilir.',
  },
  {
    term: 'Sadece yetkili olduğun ağda kullan',
    detail: 'Bu panel tamamen pasif — seçtiğin ağ arayüzünde zaten akan trafiği dinler, hiçbir şey göndermez. Kendi ev/ofis ağını izlemek senin yetkinde; şirketin ağını izlemek için kendi onayının/yetkinin olması gerekir.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>IDS Monitor Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
