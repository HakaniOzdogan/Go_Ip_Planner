<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ChevronDown, ChevronUp, Inbox, List, MessageSquare, Play, ShieldCheck, ShieldOff, Square } from '@lucide/vue'
import { getLocalAddressInfo, streamMailReceiver } from '../services/mailReceiverApi'
import { closePort, FirewallApiError, getFirewallStatus, openPort } from '../services/firewallApi'
import type { LocalAddressInfo, MailReceiverLine, ReceivedMail } from '../types/mailReceiver'
import type { FirewallRuleStatus } from '../types/firewall'

const port = ref(2525)
const listening = ref(false)
const statusMessage = ref('')
const errorMessage = ref('')

const addressInfo = ref<LocalAddressInfo | null>(null)
onMounted(async () => {
  try {
    addressInfo.value = await getLocalAddressInfo()
  } catch {
    addressInfo.value = null
  }
})

const firewallStatus = ref<FirewallRuleStatus | null>(null)
const firewallBusy = ref(false)
const firewallError = ref('')

async function runFirewallAction(action: () => Promise<FirewallRuleStatus>) {
  firewallBusy.value = true
  firewallError.value = ''
  try {
    firewallStatus.value = await action()
  } catch (err) {
    firewallError.value = err instanceof FirewallApiError ? err.message : 'Firewall action failed.'
  } finally {
    firewallBusy.value = false
  }
}

const openFirewall = () => runFirewallAction(() => openPort(port.value))
const closeFirewall = () => runFirewallAction(() => closePort(port.value))
const checkFirewall = () => runFirewallAction(() => getFirewallStatus(port.value))

type TranscriptEntry =
  | { kind: 'connection'; connectionId: string; remoteAddr: string }
  | { kind: 'line'; connectionId: string; line: MailReceiverLine }

const transcript = ref<TranscriptEntry[]>([])
const mails = ref<ReceivedMail[]>([])
const expanded = ref<Set<string>>(new Set())

let stop: (() => void) | null = null

function start() {
  if (listening.value) return
  errorMessage.value = ''
  statusMessage.value = ''
  stop = streamMailReceiver(port.value, {
    onStarted: () => {
      listening.value = true
    },
    onConnection: (event) => {
      transcript.value.push({ kind: 'connection', connectionId: event.connectionId, remoteAddr: event.remoteAddr })
    },
    onLine: (event) => {
      transcript.value.push({ kind: 'line', connectionId: event.connectionId, line: event.line })
    },
    onMessage: (event) => {
      mails.value.unshift(event.mail)
    },
    onStopped: (message) => {
      listening.value = false
      statusMessage.value = message || 'Dinleme durduruldu.'
    },
    onError: (message) => {
      listening.value = false
      errorMessage.value = message
    },
  })
}

function stopListening() {
  stop?.()
  stop = null
  listening.value = false
  statusMessage.value = 'Dinleme durduruldu.'
}

function toggleExpanded(id: string) {
  if (expanded.value.has(id)) {
    expanded.value.delete(id)
  } else {
    expanded.value.add(id)
  }
}

// "Konuşma" görünümü: mails.value zaten en yeni önce sırayla tutuluyor
// (unshift ile ekleniyor) — sohbet ekranı gibi okunması için burada
// filtrelenip kronolojik sıraya (eskiden yeniye) çevriliyor.
const viewMode = ref<'list' | 'conversation'>('list')
const filterAddress = ref('')

const filteredMails = computed(() => {
  const needle = filterAddress.value.trim().toLowerCase()
  if (!needle) return mails.value
  return mails.value.filter((mail) => mail.to.some((addr) => addr.toLowerCase().includes(needle)))
})

const conversationMails = computed(() => [...filteredMails.value].reverse())

onUnmounted(() => stop?.())
</script>

<template>
  <section class="panel mail-receiver">
    <div class="panel-title">
      <Inbox :size="18" />
      <h2>Mail Receiver</h2>
    </div>

    <section v-if="addressInfo" class="receiver-address-card">
      <h3 class="whois-section-title">Adres Bilgisi</h3>
      <p v-if="addressInfo.addresses.length" class="receiver-address-text">
        Sana mail göndermek isteyenler şu adresi kullanabilir:
        <strong v-for="ip in addressInfo.addresses" :key="ip" class="dns-mono">{{ ip }}:{{ port }}</strong>
      </p>
      <p v-else class="receiver-address-text">Yerel ağ IP'si bulunamadı.</p>
      <p class="receiver-address-meta">Hostname: <span class="dns-mono">{{ addressInfo.hostname }}</span> · Bu adres sadece aynı ağdaki (LAN) makinelerden erişilebilir; internetten erişim için ayrıca port yönlendirme ve bir MX kaydı gerekir.</p>
    </section>

    <section class="receiver-firewall-card">
      <h3 class="whois-section-title">Güvenlik Duvarı (Windows Firewall)</h3>
      <p class="receiver-address-meta">
        Bu port için gerçek bir Windows Güvenlik Duvarı kuralı ekler/kaldırır — <strong>yönetici (Administrator) yetkisi gerektirir.</strong>
        Backend normal kullanıcıyla çalışıyorsa komut erişim reddiyle başarısız olur, ham çıktı aşağıda gösterilir.
      </p>
      <div class="button-row">
        <button class="secondary-button" type="button" :disabled="firewallBusy" @click="openFirewall">
          <ShieldCheck :size="14" />
          <span>Kuralı Ekle (Portu Aç)</span>
        </button>
        <button class="secondary-button" type="button" :disabled="firewallBusy" @click="closeFirewall">
          <ShieldOff :size="14" />
          <span>Kuralı Kaldır (Portu Kapat)</span>
        </button>
        <button class="text-button" type="button" :disabled="firewallBusy" @click="checkFirewall">
          <span>Durumu Kontrol Et</span>
        </button>
      </div>
      <p v-if="firewallError" class="inline-error">{{ firewallError }}</p>
      <template v-if="firewallStatus">
        <p class="mail-result-banner" :class="firewallStatus.success ? 'ok' : 'bad'">
          Kural "{{ firewallStatus.ruleName }}": {{ firewallStatus.open ? 'açık' : 'kapalı' }}
          <template v-if="!firewallStatus.success"> — işlem başarısız oldu, aşağıdaki ham çıktıya bak.</template>
        </p>
        <pre v-if="firewallStatus.detail" class="mail-step-response dns-mono receiver-mail-raw">{{ firewallStatus.detail }}</pre>
      </template>
    </section>

    <form class="mail-form" @submit.prevent="listening ? stopListening() : start()">
      <div class="field-row">
        <label class="field">
          <span>Port</span>
          <input v-model.number="port" type="number" min="1" max="65535" :disabled="listening" />
        </label>
        <label class="field">
          <span>Durum</span>
          <span class="status-pill" :class="listening ? 'ok' : ''">
            {{ listening ? 'Dinliyor' : 'Durduruldu' }}
          </span>
        </label>
      </div>
      <button v-if="!listening" class="primary-button" type="submit">
        <Play :size="16" />
        <span>Dinlemeye Başla</span>
      </button>
      <button v-else class="secondary-button" type="submit">
        <Square :size="16" />
        <span>Durdur</span>
      </button>
    </form>

    <p v-if="errorMessage" class="inline-error">{{ errorMessage }}</p>
    <p v-if="statusMessage && !errorMessage" class="mail-receiver-status-note">{{ statusMessage }}</p>

    <section v-if="mails.length" class="mail-receiver-mails">
      <div class="receiver-mails-head">
        <h3 class="whois-section-title">Gelen Mesajlar ({{ filteredMails.length }})</h3>
        <div class="button-row">
          <button type="button" class="secondary-button" :class="{ active: viewMode === 'list' }" @click="viewMode = 'list'">
            <List :size="14" />
            <span>Liste</span>
          </button>
          <button type="button" class="secondary-button" :class="{ active: viewMode === 'conversation' }" @click="viewMode = 'conversation'">
            <MessageSquare :size="14" />
            <span>Konuşma</span>
          </button>
        </div>
      </div>

      <label class="field receiver-filter-field">
        <span>Adrese göre filtrele (RCPT TO)</span>
        <input v-model="filterAddress" autocomplete="off" placeholder="ör. sen@ornek.com — boş bırakırsan hepsi görünür" />
      </label>

      <template v-if="viewMode === 'list'">
        <div v-for="mail in filteredMails" :key="mail.id" class="receiver-mail-card">
          <div class="receiver-mail-head" @click="toggleExpanded(mail.id)">
            <div>
              <strong>{{ mail.subject || '(konu yok)' }}</strong>
              <div class="receiver-mail-meta">{{ mail.from }} → {{ mail.to.join(', ') }} · {{ mail.remoteAddr }} · {{ mail.receivedAt }}</div>
            </div>
            <ChevronUp v-if="expanded.has(mail.id)" :size="16" />
            <ChevronDown v-else :size="16" />
          </div>
          <pre v-if="expanded.has(mail.id)" class="mail-step-response dns-mono receiver-mail-raw">{{ mail.raw }}</pre>
        </div>
      </template>

      <ol v-else class="receiver-conversation">
        <li v-for="mail in conversationMails" :key="mail.id" class="receiver-bubble">
          <div class="receiver-bubble-head">
            <strong>{{ mail.from }}</strong>
            <span class="receiver-bubble-time">{{ mail.receivedAt }}</span>
          </div>
          <div class="receiver-bubble-subject">{{ mail.subject || '(konu yok)' }}</div>
          <pre class="receiver-bubble-body dns-mono">{{ mail.raw }}</pre>
        </li>
        <li v-if="!conversationMails.length" class="dns-empty">Bu adrese henüz gelen bir mesaj yok.</li>
      </ol>
    </section>

    <section v-if="transcript.length" class="mail-receiver-transcript">
      <h3 class="whois-section-title">Ham Konuşma</h3>
      <ol class="mail-conversation">
        <li v-for="(entry, index) in transcript" :key="index" class="mail-step">
          <template v-if="entry.kind === 'connection'">
            <div class="mail-step-command dns-mono">[{{ entry.connectionId }}] bağlantı geldi: {{ entry.remoteAddr }}</div>
          </template>
          <template v-else>
            <div class="mail-step-command dns-mono">[{{ entry.connectionId }}] C: {{ entry.line.command }}</div>
            <pre class="mail-step-response dns-mono">[{{ entry.connectionId }}] S: [{{ entry.line.code }}] {{ entry.line.response }}</pre>
          </template>
        </li>
      </ol>
    </section>
  </section>
</template>
