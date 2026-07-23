<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Neden önce port taranıyor',
    detail: 'SMTP formunu doldurmadan önce hedef sunucunun 25/465/587/2525 gibi yaygın mail portlarından hangisinin gerçekten açık olduğunu görmek, "kapalı bir porta elle form doldurup zaman kaybetmeyi" önler.',
  },
  {
    term: 'Konuşmanın adımları',
    detail: 'EHLO (kendini tanıt, sunucu eskiyse HELO\'ya düşülür) → MAIL FROM (gönderen) → RCPT TO (alıcı) → DATA (başlıklar + gövde) → QUIT. Her adımın gönderilen komutu ve sunucunun ham yanıtı aynen gösterilir.',
  },
  {
    term: 'Kimlik doğrulama (AUTH LOGIN)',
    detail: 'Kullanıcı adı/parola girersen EHLO\'dan sonra, mail göndermeden önce AUTH LOGIN denenir — birçok şirket içi röle, dışarıya mail için kimlik doğrulama ister. Alanları boş bırakırsan bu adım tamamen atlanır. Kimlik bilgileri konuşma transkriptinde asla açık gösterilmez (base64\'e çevrilip gönderilir, ekranda "(username/password, base64-encoded — not shown)" olarak görünür).',
  },
  {
    term: 'STARTTLS desteklenmiyor',
    detail: 'Bu panel sadece düz metin (plaintext) SMTP konuşması yapar, şifreli bağlantıya yükseltme yapmaz. Sunucunuz TLS\'i zorunlu tutuyorsa bağlantı MAIL FROM/RCPT TO/DATA aşamalarından birinde reddedilebilir — bu bir hata değil, sunucunun güvenlik politikasıdır.',
  },
  {
    term: 'Sadece yetkili olduğunuz sunucularda kullanın',
    detail: 'Bu araç, kendi kontrolünüzdeki veya test etme yetkiniz olan bir mail sunucusuna karşı manuel doğrulama yapmak için tasarlandı. Başkasına ait sunuculara izinsiz mail göndermek/deneme yapmak için kullanılmamalıdır.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>Mail Sender Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
