<script setup lang="ts">
import { ref } from 'vue'
import { Ban, Mail, Radar, RefreshCw, Send } from '@lucide/vue'
import { scanPorts, PortCheckApiError } from '../services/portCheckApi'
import { startMailSession, advanceMailSession, MailSendApiError } from '../services/mailSendApi'
import type { PortScanResult } from '../types/portCheck'
import type { AdvanceAction, AdvanceRequest, MailStage, MailStep } from '../types/mailSend'

// The mail ports worth checking before anyone bothers connecting: 25
// (plain SMTP), 465 (SMTPS), 587 (submission), 2525 (a common fallback
// some providers use when 25 is blocked by an ISP).
const mailPorts = [25, 465, 587, 2525]

const host = ref('')
const scanning = ref(false)
const scanError = ref('')
const scanResult = ref<PortScanResult | null>(null)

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

const port = ref(25)
const heloName = ref(window.location.hostname || 'mail-sender-panel.local')
const username = ref('')
const password = ref('')
const from = ref('')
const to = ref('')
const subject = ref('SMTP Test')
const body = ref('This is a test message sent from the Mail Sender panel.')

const connecting = ref(false)
const connectError = ref('')
const advancing = ref(false)
const advanceError = ref('')

const sessionId = ref<string | null>(null)
const stage = ref<MailStage | null>(null)
const transcript = ref<MailStep[]>([])
const done = ref(false)
const success = ref(false)
const failedAt = ref('')
const aborted = ref(false)

async function connect() {
  connecting.value = true
  connectError.value = ''
  reset(false)
  try {
    const result = await startMailSession({
      host: host.value.trim(),
      port: port.value,
      heloName: heloName.value.trim(),
    })
    transcript.value.push(...result.steps)
    if (result.done) {
      done.value = true
      success.value = result.success
      failedAt.value = result.failedAt ?? ''
    } else {
      sessionId.value = result.sessionId ?? null
      stage.value = result.stage ?? null
    }
  } catch (err) {
    connectError.value = err instanceof MailSendApiError ? err.message : 'Connection failed.'
  } finally {
    connecting.value = false
  }
}

async function advance(action: AdvanceAction, payload: Partial<AdvanceRequest> = {}) {
  if (!sessionId.value) return
  advancing.value = true
  advanceError.value = ''
  try {
    const result = await advanceMailSession(sessionId.value, { action, ...payload })
    transcript.value.push(...result.steps)
    if (result.done) {
      done.value = true
      success.value = result.success
      failedAt.value = result.failedAt ?? ''
      aborted.value = action === 'ABORT'
      stage.value = null
      sessionId.value = null
    } else {
      stage.value = result.stage ?? null
    }
  } catch (err) {
    advanceError.value = err instanceof MailSendApiError ? err.message : 'Action failed.'
  } finally {
    advancing.value = false
  }
}

const sendEhlo = () => advance('EHLO')
const sendAuth = () => advance('AUTH', { username: username.value.trim(), password: password.value })
const skipAuth = () => advance('SKIP_AUTH')
const sendMailFrom = () => advance('MAIL_FROM', { from: from.value.trim() })
const sendRcptTo = () => advance('RCPT_TO', { to: to.value.trim() })
const sendData = () => advance('DATA', { subject: subject.value, body: body.value })
const abortSession = () => advance('ABORT')

function reset(clearTranscript = true) {
  sessionId.value = null
  stage.value = null
  done.value = false
  success.value = false
  failedAt.value = ''
  aborted.value = false
  connectError.value = ''
  advanceError.value = ''
  if (clearTranscript) transcript.value = []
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
        <input v-model="host" autocomplete="off" placeholder="mail.company.local veya 10.0.0.5" :disabled="!!sessionId" />
      </label>
      <button class="secondary-button" type="button" :disabled="!host.trim() || scanning || !!sessionId" @click="scan">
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

    <!-- Step 1: connect — only shown before a session exists -->
    <form v-if="!sessionId && !done" class="mail-form" @submit.prevent="connect">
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
      <button class="primary-button" type="submit" :disabled="!host.trim() || connecting">
        <Send :size="16" />
        <span>{{ connecting ? 'Bağlanıyor' : 'Bağlan' }}</span>
      </button>
    </form>

    <p v-if="connectError" class="inline-error">{{ connectError }}</p>

    <!-- Step-by-step confirmation panel — one block per pending stage -->
    <div v-if="sessionId" class="mail-stage-panel">
      <form v-if="stage === 'EHLO'" class="mail-form" @submit.prevent="sendEhlo">
        <p class="mail-stage-hint">Sunucu bağlantıyı kabul etti. Devam etmek için kendini tanıt (EHLO).</p>
        <button class="primary-button" type="submit" :disabled="advancing">
          <span>{{ advancing ? 'Gönderiliyor' : 'EHLO Gönder' }}</span>
        </button>
      </form>

      <form v-else-if="stage === 'AUTH'" class="mail-form" @submit.prevent="sendAuth">
        <p class="mail-stage-hint">Sunucu kimlik doğrulama istiyorsa doldur; istemiyorsa atla.</p>
        <div class="field-row">
          <label class="field">
            <span>Kullanıcı Adı (opsiyonel)</span>
            <input v-model="username" autocomplete="off" />
          </label>
          <label class="field">
            <span>Parola (opsiyonel)</span>
            <input v-model="password" type="password" autocomplete="off" />
          </label>
        </div>
        <div class="button-row">
          <button class="primary-button" type="submit" :disabled="advancing || !username.trim() || !password">
            <span>AUTH ile Devam Et</span>
          </button>
          <button class="secondary-button" type="button" :disabled="advancing" @click="skipAuth">
            <span>AUTH'ı Atla</span>
          </button>
        </div>
      </form>

      <form v-else-if="stage === 'MAIL_FROM'" class="mail-form" @submit.prevent="sendMailFrom">
        <label class="field">
          <span>Kimden (MAIL FROM)</span>
          <input v-model="from" autocomplete="off" placeholder="you@example.com" />
        </label>
        <button class="primary-button" type="submit" :disabled="advancing || !from.trim()">
          <span>{{ advancing ? 'Gönderiliyor' : 'Gönder (MAIL FROM)' }}</span>
        </button>
      </form>

      <form v-else-if="stage === 'RCPT_TO'" class="mail-form" @submit.prevent="sendRcptTo">
        <label class="field">
          <span>Kime (RCPT TO)</span>
          <input v-model="to" autocomplete="off" placeholder="recipient@example.com" />
        </label>
        <button class="primary-button" type="submit" :disabled="advancing || !to.trim()">
          <span>{{ advancing ? 'Gönderiliyor' : 'Gönder (RCPT TO)' }}</span>
        </button>
      </form>

      <form v-else-if="stage === 'DATA'" class="mail-form" @submit.prevent="sendData">
        <label class="field">
          <span>Konu</span>
          <input v-model="subject" autocomplete="off" />
        </label>
        <label class="field">
          <span>Mesaj</span>
          <textarea v-model="body" rows="4"></textarea>
        </label>
        <button class="primary-button" type="submit" :disabled="advancing">
          <span>{{ advancing ? 'Gönderiliyor' : 'Mesajı Gönder (DATA)' }}</span>
        </button>
      </form>

      <p v-if="advanceError" class="inline-error">{{ advanceError }}</p>

      <button class="text-button mail-abort-button" type="button" :disabled="advancing" @click="abortSession">
        <Ban :size="14" />
        <span>İptal / Bağlantıyı Kapat</span>
      </button>
    </div>

    <template v-if="done">
      <p class="mail-result-banner" :class="success ? 'ok' : 'bad'">
        <template v-if="aborted">Bağlantı iptal edildi.</template>
        <template v-else-if="success">Mesaj sunucu tarafından kabul edildi.</template>
        <template v-else>Gönderim "{{ failedAt }}" adımında durdu.</template>
      </p>
      <button class="secondary-button" type="button" @click="reset(true)">
        <RefreshCw :size="14" />
        <span>Yeniden Başla</span>
      </button>
    </template>

    <ol v-if="transcript.length" class="mail-conversation">
      <li v-for="(step, index) in transcript" :key="index" class="mail-step">
        <div v-if="step.command" class="mail-step-command dns-mono">C: {{ step.command }}</div>
        <pre class="mail-step-response dns-mono">S: [{{ step.code || '—' }}] {{ step.response }}</pre>
      </li>
    </ol>
  </section>
</template>
