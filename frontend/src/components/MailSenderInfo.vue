<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Neden önce port taranıyor',
    detail: 'SMTP formunu doldurmadan önce hedef sunucunun 25/465/587/2525 gibi yaygın mail portlarından hangisinin gerçekten açık olduğunu görmek, "kapalı bir porta elle form doldurup zaman kaybetmeyi" önler.',
  },
  {
    term: 'Adım adım, onaylayarak ilerleme',
    detail: 'Bağlandıktan sonra konuşma tek seferde otomatik akmaz — EHLO, AUTH, MAIL FROM, RCPT TO ve DATA\'nın her biri ayrı bir ekranda, sen o adımı tetikleyene kadar beklenir. Sunucu bir adımı reddederse orada durulur; istersen "İptal" ile bağlantıyı istediğin an kapatabilirsin. Başarılı DATA\'nın ardından QUIT otomatik gönderilir (bu kısımda onaylanacak bir karar yok, sadece bağlantı temizliği).',
  },
  {
    term: 'Bağlantı 5 dakika sonra otomatik kapanır',
    detail: 'Bir aşamada 5 dakikadan uzun süre işlem yapılmazsa sunucu tarafındaki oturum otomatik kapatılır ("session expired") — sekmeyi yarıda bırakıp gidersen açık bir bağlantı sonsuza dek beklemez.',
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
