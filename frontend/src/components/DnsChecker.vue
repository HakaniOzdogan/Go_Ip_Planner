<script setup lang="ts">
import { computed, ref } from 'vue'
import { CircleCheck, CircleX, Clock, Globe } from '@lucide/vue'
import { checkDns, DnsCheckApiError } from '../services/dnsCheckApi'
import DnsPropagationMap from './DnsPropagationMap.vue'
import { dnsRecordTypeInfo, dnsRecordTypeOrder } from '../data/dnsRecordTypes'
import type { DnsCheckResult, DnsMapPin, DnsRecordType, DnsServerResult } from '../types/dnsCheck'

const recordTypes = dnsRecordTypeOrder

const domain = ref('')
const recordType = ref<DnsRecordType>('A')
const loading = ref(false)
const error = ref('')
const result = ref<DnsCheckResult | null>(null)

const isPtr = computed(() => recordType.value === 'PTR')

// Mirrors the backend's resolver list (dnscheck_service.go) so the map has
// something to show before the first check ever runs — same locations the
// grid below will populate once a query actually resolves.
const defaultResolverPins: DnsMapPin[] = [
  { provider: 'Google Public DNS', location: 'Mountain View, USA', countryCode: 'us', server: '8.8.8.8', lat: 37.4, lon: -122.1 },
  { provider: 'Cloudflare', location: 'San Francisco, USA', countryCode: 'us', server: '1.1.1.1', lat: 37.8, lon: -122.4 },
  { provider: 'Quad9', location: 'Zurich, Switzerland', countryCode: 'ch', server: '9.9.9.9', lat: 47.4, lon: 8.5 },
  { provider: 'OpenDNS (Cisco)', location: 'San Jose, USA', countryCode: 'us', server: '208.67.222.222', lat: 37.3, lon: -121.9 },
  { provider: 'Comodo Secure DNS', location: 'Clifton, USA', countryCode: 'us', server: '8.26.56.26', lat: 40.9, lon: -74.2 },
  { provider: 'Verisign', location: 'Reston, USA', countryCode: 'us', server: '64.6.64.6', lat: 38.96, lon: -77.36 },
  { provider: 'AdGuard DNS', location: 'Limassol, Cyprus', countryCode: 'cy', server: '94.140.14.14', lat: 34.7, lon: 33.0 },
  { provider: 'CleanBrowsing', location: 'Los Angeles, USA', countryCode: 'us', server: '185.228.168.9', lat: 34.05, lon: -118.24 },
  { provider: 'Yandex DNS', location: 'Moscow, Russia', countryCode: 'ru', server: '77.88.8.8', lat: 55.75, lon: 37.6 },
  { provider: 'DNS.WATCH', location: 'Kaiserslautern, Germany', countryCode: 'de', server: '84.200.69.80', lat: 49.44, lon: 7.77 },
  { provider: 'Level3 / CenturyLink', location: 'Denver, USA', countryCode: 'us', server: '4.2.2.1', lat: 39.74, lon: -104.99 },
  { provider: 'UncensoredDNS', location: 'Copenhagen, Denmark', countryCode: 'dk', server: '91.239.100.100', lat: 55.68, lon: 12.57 },
]

async function submit() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    result.value = await checkDns({ domain: domain.value.trim(), recordType: recordType.value })
  } catch (err) {
    error.value = err instanceof DnsCheckApiError ? err.message : 'DNS check failed.'
  } finally {
    loading.value = false
  }
}

const progressPct = computed(() => {
  if (!result.value || result.value.totalCount === 0) return 0
  return Math.round((result.value.resolvedCount / result.value.totalCount) * 100)
})

// Country flags are rendered from the ISO code without any image asset: the
// two Unicode "regional indicator" characters for a code like "us" combine
// into the 🇺🇸 emoji glyph automatically wherever emoji are supported.
function flagEmoji(countryCode: string): string {
  return countryCode
    .toUpperCase()
    .replace(/./g, (char) => String.fromCodePoint(127397 + char.charCodeAt(0)))
}

function statusLabel(server: DnsServerResult): string {
  if (server.status === 'resolved') return 'Propagated'
  if (server.status === 'notFound') return 'Not found'
  return 'Error'
}
</script>

<template>
  <section class="panel dns-checker">
    <div class="panel-title">
      <Globe :size="18" />
      <h2>DNS Checker</h2>
    </div>

    <form class="dns-form" @submit.prevent="submit">
      <label class="field dns-domain-field">
        <span>{{ isPtr ? 'IP address' : 'Domain' }}</span>
        <input v-model="domain" autocomplete="off" :placeholder="isPtr ? '8.8.8.8' : 'example.com'" />
      </label>

      <label class="field dns-record-field">
        <span>Record type</span>
        <select v-model="recordType">
          <option v-for="type in recordTypes" :key="type" :value="type">{{ type }}</option>
        </select>
      </label>

      <button class="primary-button" type="submit" :disabled="!domain.trim() || loading">
        <Globe :size="16" />
        <span>{{ loading ? 'Checking' : 'Check Propagation' }}</span>
      </button>
    </form>

    <p class="dns-record-note">{{ dnsRecordTypeInfo[recordType].short }}</p>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <DnsPropagationMap :servers="result?.servers ?? defaultResolverPins" />

    <div v-if="result" class="dns-summary">
      <div class="dns-summary-row">
        <span class="dns-query">{{ result.domain }} · {{ result.recordType }}</span>
        <span class="dns-status" :class="result.propagated ? 'ok' : 'bad'">
          <CircleCheck v-if="result.propagated" :size="16" />
          <CircleX v-else :size="16" />
          {{ result.propagated ? 'Propagated everywhere' : 'Not fully propagated' }}
        </span>
      </div>
      <div class="dns-progress-track">
        <div class="dns-progress-fill" :style="{ width: progressPct + '%' }"></div>
      </div>
      <span class="dns-progress-label">{{ result.resolvedCount }} / {{ result.totalCount }} resolvers resolved this record</span>
    </div>

    <div v-if="result" class="dns-grid">
      <div v-for="server in result.servers" :key="server.server" class="dns-server-card" :class="server.status">
        <div class="dns-server-head">
          <span class="dns-flag">{{ flagEmoji(server.countryCode) }}</span>
          <div class="dns-server-name">
            <span class="dns-provider">{{ server.provider }}</span>
            <span class="dns-location">{{ server.location }}</span>
          </div>
          <span class="dns-server-status" :class="server.status === 'resolved' ? 'ok' : 'bad'">
            <CircleCheck v-if="server.status === 'resolved'" :size="14" />
            <CircleX v-else :size="14" />
            {{ statusLabel(server) }}
          </span>
        </div>

        <div class="dns-server-body">
          <ul v-if="server.records?.length" class="dns-records">
            <li v-for="rec in server.records" :key="rec" class="dns-mono">{{ rec }}</li>
          </ul>
          <p v-else-if="server.status === 'notFound'" class="dns-empty">No {{ result.recordType }} record found.</p>
          <p v-else-if="server.error" class="dns-empty">{{ server.error }}</p>
        </div>

        <div class="dns-server-foot">
          <span class="dns-mono">{{ server.server }}</span>
          <span class="dns-duration"><Clock :size="12" /> {{ server.durationMs }}ms</span>
        </div>
      </div>
    </div>

    <div v-if="result" class="dns-record-explainer">
      <span class="dns-record-explainer-type">{{ result.recordType }} record</span>
      <span class="dns-record-explainer-expansion">({{ dnsRecordTypeInfo[result.recordType].expansion }})</span>
      <p class="dns-record-explainer-text">{{ dnsRecordTypeInfo[result.recordType].short }}</p>
    </div>
  </section>
</template>
