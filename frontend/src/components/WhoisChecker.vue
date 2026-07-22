<script setup lang="ts">
import { ref } from 'vue'
import { Calendar, ChevronDown, ChevronUp, Globe2, Search, Server, ShieldCheck, Tag } from '@lucide/vue'
import { lookupWhois, WhoisApiError } from '../services/whoisApi'
import type { WhoisResult } from '../types/whois'

const domain = ref('')
const loading = ref(false)
const error = ref('')
const result = ref<WhoisResult | null>(null)
const showRaw = ref(false)

async function submit() {
  loading.value = true
  error.value = ''
  result.value = null
  showRaw.value = false
  try {
    result.value = await lookupWhois({ domain: domain.value.trim() })
  } catch (err) {
    error.value = err instanceof WhoisApiError ? err.message : 'WHOIS lookup failed.'
  } finally {
    loading.value = false
  }
}

function hasSummary(r: WhoisResult): boolean {
  return Boolean(
    r.registrar || r.creationDate || r.updatedDate || r.expiryDate ||
    r.registrantOrg || r.registrantCountry || r.nameServers?.length || r.statuses?.length || r.dnssec,
  )
}
</script>

<template>
  <section class="panel whois-checker">
    <div class="panel-title">
      <Search :size="18" />
      <h2>WHOIS Checker</h2>
    </div>

    <form class="whois-form" @submit.prevent="submit">
      <label class="field whois-domain-field">
        <span>Domain</span>
        <input v-model="domain" autocomplete="off" placeholder="example.com" />
      </label>

      <button class="primary-button" type="submit" :disabled="!domain.trim() || loading">
        <Search :size="16" />
        <span>{{ loading ? 'Looking up' : 'Lookup' }}</span>
      </button>
    </form>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <div v-if="result" class="whois-chain">
      <span v-for="(server, index) in result.queriedServers" :key="server" class="whois-chain-item">
        <span class="whois-chain-server">{{ server }}</span>
        <span v-if="index < result.queriedServers.length - 1" class="whois-chain-arrow">→</span>
      </span>
    </div>

    <div v-if="result && hasSummary(result)" class="whois-summary-grid">
      <div v-if="result.registrar" class="whois-summary-card">
        <div class="whois-summary-label"><Tag :size="14" /> Registrar</div>
        <div class="whois-summary-value">{{ result.registrar }}</div>
        <a v-if="result.registrarUrl" :href="result.registrarUrl" target="_blank" rel="noopener noreferrer" class="whois-summary-link">{{ result.registrarUrl }}</a>
      </div>

      <div v-if="result.creationDate || result.updatedDate || result.expiryDate" class="whois-summary-card">
        <div class="whois-summary-label"><Calendar :size="14" /> Dates</div>
        <dl class="whois-date-list">
          <div v-if="result.creationDate"><dt>Created</dt><dd>{{ result.creationDate }}</dd></div>
          <div v-if="result.updatedDate"><dt>Updated</dt><dd>{{ result.updatedDate }}</dd></div>
          <div v-if="result.expiryDate"><dt>Expires</dt><dd>{{ result.expiryDate }}</dd></div>
        </dl>
      </div>

      <div v-if="result.registrantOrg || result.registrantCountry" class="whois-summary-card">
        <div class="whois-summary-label"><Globe2 :size="14" /> Registrant</div>
        <div v-if="result.registrantOrg" class="whois-summary-value">{{ result.registrantOrg }}</div>
        <div v-if="result.registrantCountry" class="whois-summary-sub">{{ result.registrantCountry }}</div>
      </div>

      <div v-if="result.dnssec" class="whois-summary-card">
        <div class="whois-summary-label"><ShieldCheck :size="14" /> DNSSEC</div>
        <div class="whois-summary-value">{{ result.dnssec }}</div>
      </div>

      <div v-if="result.nameServers?.length" class="whois-summary-card whois-summary-card-wide">
        <div class="whois-summary-label"><Server :size="14" /> Name Servers</div>
        <ul class="whois-tag-list">
          <li v-for="ns in result.nameServers" :key="ns" class="dns-mono">{{ ns }}</li>
        </ul>
      </div>

      <div v-if="result.statuses?.length" class="whois-summary-card whois-summary-card-wide">
        <div class="whois-summary-label">Status</div>
        <ul class="whois-tag-list">
          <li v-for="status in result.statuses" :key="status">{{ status }}</li>
        </ul>
      </div>
    </div>

    <p v-else-if="result" class="empty-state">
      No structured fields could be parsed from this response — the registry for this TLD likely uses a non-standard format. See the raw text below.
    </p>

    <div v-if="result" class="whois-raw-wrap">
      <button type="button" class="secondary-button whois-raw-toggle" @click="showRaw = !showRaw">
        <ChevronUp v-if="showRaw" :size="14" />
        <ChevronDown v-else :size="14" />
        <span>{{ showRaw ? 'Hide raw WHOIS response' : 'Show raw WHOIS response' }}</span>
      </button>
      <pre v-if="showRaw" class="whois-raw dns-mono">{{ result.raw }}</pre>
    </div>
  </section>
</template>
