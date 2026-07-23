<script setup lang="ts">
import { ref } from 'vue'
import { Mail, Radar, Send } from '@lucide/vue'
import { scanPorts, PortCheckApiError } from '../services/portCheckApi'
import { sendMail, MailSendApiError } from '../services/mailSendApi'
import type { PortScanResult } from '../types/portCheck'
import type { MailSendResult } from '../types/mailSend'

// The mail ports worth checking before anyone bothers filling in the SMTP
// form: 25 (plain SMTP), 465 (SMTPS), 587 (submission), 2525 (a common
// fallback some providers use when 25 is blocked by an ISP).
const mailPorts = [25, 465, 587, 2525]

const host = ref('')
const scanning = ref(false)
const scanError = ref('')
const scanResult = ref<PortScanResult | null>(null)

const port = ref(25)
const heloName = ref(window.location.hostname || 'mail-sender-panel.local')
const from = ref('')
const to = ref('')
const subject = ref('SMTP Test')
const body = ref('This is a test message sent from the Mail Sender panel.')
const username = ref('')
const password = ref('')

const loading = ref(false)
const error = ref('')
const result = ref<MailSendResult | null>(null)

async function scan() {
  const trimmed = host.value.trim()
  if (!trimmed) return
  scanning.value = true
  scanError.value = ''
  scanResult.value = null
  try {
    scanResult.value = await scanPorts(trimmed, mailPorts)
    const firstOpen = scanResult.value.results.find((r) => r.status === 'open')
    if (firstOpen) port.value = firstOpen.port
  } catch (err) {
    scanError.value = err instanceof PortCheckApiError ? err.message : 'Port scan failed.'
  } finally {
    scanning.value = false
  }
}

async function submit() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    result.value = await sendMail({
      host: host.value.trim(),
      port: port.value,
      heloName: heloName.value.trim(),
      from: from.value.trim(),
      to: to.value.trim(),
      subject: subject.value,
      body: body.value,
      username: username.value.trim(),
      password: password.value,
    })
  } catch (err) {
    error.value = err instanceof MailSendApiError ? err.message : 'Mail send failed.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="panel mail-sender">
    <div class="panel-title">
      <Mail :size="18" />
      <h2>Mail Sender</h2>
    </div>

    <div class="mail-scan-row field-with-action">
      <label class="field mail-host-field">
        <span>Sunucu (Host)</span>
        <input v-model="host" autocomplete="off" placeholder="mail.company.local veya 10.0.0.5" />
      </label>
      <button class="secondary-button" type="button" :disabled="!host.trim() || scanning" @click="scan">
        <Radar :size="16" />
        <span>{{ scanning ? 'Taranıyor' : 'Portları Tara' }}</span>
      </button>
    </div>

    <p v-if="scanError" class="inline-error">{{ scanError }}</p>

    <ul v-if="scanResult" class="mail-port-list">
      <li v-for="r in scanResult.results" :key="r.port" class="mail-port-chip" :class="r.status">
        {{ r.port }} — {{ r.status }}
      </li>
    </ul>

    <form class="mail-form" @submit.prevent="submit">
      <div class="field-row">
        <label class="field">
          <span>Port</span>
          <input v-model.number="port" type="number" min="1" max="65535" />
        </label>
        <label class="field">
          <span>HELO Adı</span>
          <input v-model="heloName" autocomplete="off" />
        </label>
      </div>

      <div class="field-row">
        <label class="field">
          <span>Kimden (MAIL FROM)</span>
          <input v-model="from" autocomplete="off" placeholder="you@example.com" />
        </label>
        <label class="field">
          <span>Kime (RCPT TO)</span>
          <input v-model="to" autocomplete="off" placeholder="recipient@example.com" />
        </label>
      </div>

      <div class="field-row">
        <label class="field">
          <span>Kullanıcı Adı (opsiyonel)</span>
          <input v-model="username" autocomplete="off" placeholder="AUTH gerekmiyorsa boş bırak" />
        </label>
        <label class="field">
          <span>Parola (opsiyonel)</span>
          <input v-model="password" type="password" autocomplete="off" placeholder="AUTH gerekmiyorsa boş bırak" />
        </label>
      </div>

      <label class="field">
        <span>Konu</span>
        <input v-model="subject" autocomplete="off" />
      </label>

      <label class="field">
        <span>Mesaj</span>
        <textarea v-model="body" rows="4"></textarea>
      </label>

      <button class="primary-button" type="submit" :disabled="!host.trim() || !from.trim() || !to.trim() || loading">
        <Send :size="16" />
        <span>{{ loading ? 'Gönderiliyor' : 'Gönder' }}</span>
      </button>
    </form>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <template v-if="result">
      <p class="mail-result-banner" :class="result.success ? 'ok' : 'bad'">
        {{ result.success ? 'Mesaj sunucu tarafından kabul edildi.' : `Gönderim "${result.failedAt}" adımında durdu.` }}
      </p>

      <ol class="mail-conversation">
        <li v-for="(step, index) in result.steps" :key="index" class="mail-step">
          <div v-if="step.command" class="mail-step-command dns-mono">C: {{ step.command }}</div>
          <pre class="mail-step-response dns-mono">S: [{{ step.code || '—' }}] {{ step.response }}</pre>
        </li>
      </ol>
    </template>
  </section>
</template>
