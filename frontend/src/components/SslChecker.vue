<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { CircleCheck, CircleX, Download, Lock, ShieldAlert } from '@lucide/vue'
import { checkSsl, SslCheckApiError } from '../services/sslCheckApi'
import { downloadBlob } from '../utils/download'
import type { SslCertificateInfo, SslCheckResult } from '../types/sslCheck'

const host = ref('')
const port = ref<number | null>(null)
const loading = ref(false)
const error = ref('')
const result = ref<SslCheckResult | null>(null)

async function submit() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    result.value = await checkSsl({ host: host.value.trim(), port: port.value || undefined })
  } catch (err) {
    error.value = err instanceof SslCheckApiError ? err.message : 'SSL check failed.'
  } finally {
    loading.value = false
  }
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
}

function chainLabel(index: number, total: number): string {
  if (index === 0) return 'Leaf'
  return index === total - 1 ? 'Root' : 'Intermediate'
}

function downloadCert(cert: SslCertificateInfo, index: number) {
  downloadBlob(`certificate-${index + 1}.pem`, cert.pem, 'application/x-pem-file')
}

onMounted(() => {
  host.value = 'google.com'
  submit()
})
</script>

<template>
  <section class="panel ssl-checker">
    <div class="panel-title">
      <Lock :size="18" />
      <h2>SSL Checker</h2>
    </div>

    <form @submit.prevent="submit">
      <label class="field">
        <span>Host</span>
        <input v-model="host" autocomplete="off" placeholder="example.com" />
      </label>

      <label class="field">
        <span>Port (optional)</span>
        <input v-model.number="port" type="number" min="1" max="65535" placeholder="443" />
      </label>

      <button class="primary-button full-width" type="submit" :disabled="!host.trim() || loading">
        <Lock :size="16" />
        <span>{{ loading ? 'Checking' : 'Check Certificate' }}</span>
      </button>
    </form>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <div v-if="result" class="ssl-summary">
      <div class="ssl-summary-row">
        <span class="ssl-host">{{ result.host }}:{{ result.port }}</span>
        <span class="ssl-protocol-badge">{{ result.protocol }}</span>
      </div>
      <span class="ssl-cipher">{{ result.cipherSuite }}</span>

      <div class="ssl-status-row">
        <span class="ssl-status" :class="result.hostnameMatches ? 'ok' : 'bad'">
          <CircleCheck v-if="result.hostnameMatches" :size="16" />
          <CircleX v-else :size="16" />
          Hostname {{ result.hostnameMatches ? 'matches' : 'does not match' }}
        </span>
        <span class="ssl-status" :class="result.chainTrusted ? 'ok' : 'bad'">
          <CircleCheck v-if="result.chainTrusted" :size="16" />
          <CircleX v-else :size="16" />
          Chain {{ result.chainTrusted ? 'trusted' : 'not trusted' }}
        </span>
      </div>

      <div v-if="result.warnings?.length" class="ssl-warnings">
        <div v-for="warning in result.warnings" :key="warning.message" class="ssl-warning">
          <p class="ssl-warning-message">
            <ShieldAlert :size="14" /> {{ warning.message }}
          </p>
          <p class="ssl-warning-reason">{{ warning.reason }}</p>
        </div>
      </div>
    </div>

    <div v-if="result" class="ssl-chain">
      <template v-for="(cert, index) in result.chain" :key="cert.serialNumber">
        <div class="ssl-cert-card">
          <div class="ssl-cert-label">{{ chainLabel(index, result.chain.length) }}</div>
          <div class="ssl-cert-subject">{{ cert.subject }}</div>
          <dl class="detail-list">
            <div>
              <dt>Issuer</dt>
              <dd>{{ cert.issuer }}</dd>
            </div>
            <div>
              <dt>Valid</dt>
              <dd>{{ formatDate(cert.notBefore) }} – {{ formatDate(cert.notAfter) }} ({{ cert.daysUntilExpiry }}d left)</dd>
            </div>
            <div v-if="cert.sans?.length">
              <dt>SANs</dt>
              <dd>{{ cert.sans.join(', ') }}</dd>
            </div>
            <div>
              <dt>Key</dt>
              <dd>{{ cert.publicKeyAlgorithm }}<span v-if="cert.keyBits"> ({{ cert.keyBits }}-bit)</span></dd>
            </div>
            <div>
              <dt>Serial Number</dt>
              <dd class="ssl-mono">{{ cert.serialNumber }}</dd>
            </div>
            <div>
              <dt>Signature Algorithm</dt>
              <dd>{{ cert.signatureAlgorithm }}</dd>
            </div>
          </dl>

          <div class="ssl-fingerprints">
            <div class="ssl-fingerprint-row">
              <span class="ssl-fingerprint-label">SHA-256</span>
              <span class="ssl-mono">{{ cert.fingerprintSha256 }}</span>
            </div>
            <div class="ssl-fingerprint-row">
              <span class="ssl-fingerprint-label">SHA-1</span>
              <span class="ssl-mono">{{ cert.fingerprintSha1 }}</span>
            </div>
            <div class="ssl-fingerprint-row">
              <span class="ssl-fingerprint-label">MD5</span>
              <span class="ssl-mono">{{ cert.fingerprintMd5 }}</span>
            </div>
          </div>
        </div>
        <div v-if="index < result.chain.length - 1" class="ssl-chain-arrow">signed by ↓</div>
      </template>
    </div>

    <div v-if="result" class="ssl-chain-links-section">
      <div class="ssl-chain-links-title">Certificate Chain</div>
      <div class="ssl-chain-links">
        <div v-for="(cert, index) in result.chain" :key="cert.serialNumber + '-link'" class="ssl-chain-link-item">
          <div class="ssl-chain-link-wrap">
            <div class="ssl-chain-link" :class="cert.verified ? 'verified' : 'broken'"></div>
            <span class="ssl-cert-tooltip">{{ cert.verificationDetail }}</span>
          </div>
          <span class="ssl-chain-link-label">{{ chainLabel(index, result.chain.length) }}</span>
          <span class="ssl-chain-link-status" :class="cert.verified ? 'ok' : 'bad'">
            {{ cert.verified ? 'Verified' : 'Broken link' }}
          </span>
          <button class="secondary-button" type="button" @click="downloadCert(cert, index)">
            <Download :size="14" />
            <span>Download</span>
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
