<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Bu panel bir sunucu, Mail Sender bir istemci',
    detail: 'Mail Sender dışarı doğru bağlanıp bir sunucuyla konuşur; bu panel ise tam tersi — kendi bilgisayarında bir port açıp gelen bağlantıları kabul eder. Kendi Mail Sender panelinle host olarak "127.0.0.1" ve aynı portu kullanarak kendine test maili gönderebilirsin.',
  },
  {
    term: 'Sadece gösterir, hiçbir yere iletmez',
    detail: 'Kabul edilen her mesaj yalnızca bu panelde (bellekte) tutulur — başka bir sunucuya relay/iletim yapılmaz. Bu yüzden açık bırakılsa bile bir "open relay" olarak kötüye kullanılamaz.',
  },
  {
    term: 'Güvenlik Duvarı kuralını artık panelden yönetebilirsin',
    detail: 'Windows Güvenlik Duvarı, varsayılan olarak gelen bağlantıları engeller. "Kuralı Ekle (Portu Aç)" butonu, o port için gerçek bir Windows Firewall kuralı ekler (netsh advfirewall komutunu backend senin adına çalıştırır) — ama bunun için backend\'in yönetici (Administrator) olarak çalışıyor olması gerekir. Normal kullanıcıyla çalışıyorsa komut erişim reddiyle başarısız olur, ham netsh çıktısı ekranda aynen gösterilir; backend\'i "Yönetici olarak çalıştır" ile yeniden başlatman gerekir.',
  },
  {
    term: 'Güvenlik notu — backend\'i ağa açık bırakma',
    detail: 'Bu uygulamanın hiçbir endpoint\'inde kimlik doğrulama yok. Güvenlik duvarı kuralı ekleyip kaldırabilen bir uç noktayı yalnızca localhost\'ta çalıştır — backend portunu (8080) bir ağa/internete açık hale getirmek, kimliği doğrulanmamış herhangi birinin bilgisayarındaki güvenlik duvarı kurallarını değiştirebilmesi anlamına gelir.',
  },
  {
    term: 'İnternetten gerçek mail almak için MX kaydı gerekir',
    detail: 'Başka bir sunucunun "bu domain\'in maili nereye gidiyor" diye sorduğunda seni bulabilmesi için domain\'ine bir MX DNS kaydı eklemen lazım — bu tamamen ayrı bir adım (DNS sağlayıcında yapılır), bu panel sadece geldiğinde kabul eden tarafı çözüyor.',
  },
  {
    term: 'AUTH/STARTTLS yok, sadece yetkili/test kullanımı için',
    detail: 'Mail Sender gibi bu alıcı da düz metin çalışır, kimlik doğrulaması istemez — herkesin her adrese "mail gönderebildiği" bir test alıcısıdır. 25 portunu doğrudan internete açık bırakmak tarama/bot trafiği çeker; bu aracı sadece kendi test amaçların için, kontrolündeki bir ağda kullan.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>Mail Receiver Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
