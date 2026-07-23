<script setup lang="ts">
import { ref } from 'vue'
import { Calendar, ChevronDown, ChevronUp, Search, Server, ShieldCheck, Tag, User } from '@lucide/vue'
import { lookupWhois, WhoisApiError } from '../services/whoisApi'
import type { WhoisContact, WhoisResult } from '../types/whois'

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

function hasContact(contact?: WhoisContact): boolean {
  if (!contact) return false
  return Object.values(contact).some((value) => Boolean(value))
}

function hasRegistrarInfo(r: WhoisResult): boolean {
  return Boolean(r.registrar || r.registrarUrl || r.registrarIanaId || r.registrarAbuseEmail || r.registrarAbusePhone)
}

function hasDates(r: WhoisResult): boolean {
  return Boolean(r.creationDate || r.updatedDate || r.expiryDate)
}

const contactSections: { key: 'registrant' | 'admin' | 'tech'; label: string }[] = [
  { key: 'registrant', label: 'Registrant' },
  { key: 'admin', label: 'Admin' },
  { key: 'tech', label: 'Tech' },
]

function contactAddress(contact: WhoisContact): string {
  return [contact.street, contact.city, contact.state, contact.postalCode, contact.country].filter(Boolean).join(', ')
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

    <template v-if="result">
      <div class="whois-chain">
        <span v-for="(server, index) in result.queriedServers" :key="server" class="whois-chain-item">
          <span class="whois-chain-server">{{ server }}</span>
          <span v-if="index < result.queriedServers.length - 1" class="whois-chain-arrow">→</span>
        </span>
      </div>

      <!-- Registrar -->
      <section v-if="hasRegistrarInfo(result)" class="whois-section">
        <h3 class="whois-section-title"><Tag :size="14" /> Registrar</h3>
        <dl class="whois-field-list">
          <div v-if="result.registrar"><dt>Name</dt><dd>{{ result.registrar }}</dd></div>
          <div v-if="result.registrarUrl"><dt>URL</dt><dd><a :href="result.registrarUrl" target="_blank" rel="noopener noreferrer">{{ result.registrarUrl }}</a></dd></div>
          <div v-if="result.registrarIanaId"><dt>IANA ID</dt><dd>{{ result.registrarIanaId }}</dd></div>
          <div v-if="result.registrarAbuseEmail"><dt>Abuse Email</dt><dd>{{ result.registrarAbuseEmail }}</dd></div>
          <div v-if="result.registrarAbusePhone"><dt>Abuse Phone</dt><dd>{{ result.registrarAbusePhone }}</dd></div>
        </dl>
      </section>

      <!-- Dates -->
      <section v-if="hasDates(result)" class="whois-section">
        <h3 class="whois-section-title"><Calendar :size="14" /> Dates</h3>
        <dl class="whois-field-list">
          <div v-if="result.creationDate"><dt>Created</dt><dd>{{ result.creationDate }}</dd></div>
          <div v-if="result.updatedDate"><dt>Updated</dt><dd>{{ result.updatedDate }}</dd></div>
          <div v-if="result.expiryDate"><dt>Expires</dt><dd>{{ result.expiryDate }}</dd></div>
        </dl>
      </section>

      <!-- Registrant / Admin / Tech contacts -->
      <section v-for="section in contactSections" :key="section.key" class="whois-section">
        <template v-if="hasContact(result[section.key])">
          <h3 class="whois-section-title"><User :size="14" /> {{ section.label }} Contact</h3>
          <dl class="whois-field-list">
            <div v-if="result[section.key].name"><dt>Name</dt><dd>{{ result[section.key].name }}</dd></div>
            <div v-if="result[section.key].organization"><dt>Organization</dt><dd>{{ result[section.key].organization }}</dd></div>
            <div v-if="contactAddress(result[section.key])"><dt>Address</dt><dd>{{ contactAddress(result[section.key]) }}</dd></div>
            <div v-if="result[section.key].phone"><dt>Phone</dt><dd>{{ result[section.key].phone }}</dd></div>
            <div v-if="result[section.key].fax"><dt>Fax</dt><dd>{{ result[section.key].fax }}</dd></div>
            <div v-if="result[section.key].email"><dt>Email</dt><dd>{{ result[section.key].email }}</dd></div>
          </dl>
        </template>
      </section>
      <p v-if="!hasContact(result.registrant) && !hasContact(result.admin) && !hasContact(result.tech)" class="whois-privacy-note">
        No registrant/admin/tech contact details were published — most registrars redact this information by default under ICANN's GDPR-driven privacy policy.
      </p>

      <!-- Name servers + status + DNSSEC -->
      <section v-if="result.nameServers?.length" class="whois-section">
        <h3 class="whois-section-title"><Server :size="14" /> Name Servers<span v-if="result.ttl" class="whois-ttl-badge">TTL {{ result.ttl }}</span></h3>
        <ul class="whois-tag-list">
          <li v-for="ns in result.nameServers" :key="ns" class="dns-mono">{{ ns }}</li>
        </ul>
      </section>

      <section v-if="result.statuses?.length || result.dnssec" class="whois-section">
        <h3 class="whois-section-title"><ShieldCheck :size="14" /> Status &amp; DNSSEC</h3>
        <div v-if="result.dnssec" class="whois-dnssec">DNSSEC: <strong>{{ result.dnssec }}</strong></div>
        <ul v-if="result.statuses?.length" class="whois-tag-list">
          <li v-for="status in result.statuses" :key="status">{{ status }}</li>
        </ul>
      </section>

      <div class="whois-raw-wrap">
        <button type="button" class="secondary-button whois-raw-toggle" @click="showRaw = !showRaw">
          <ChevronUp v-if="showRaw" :size="14" />
          <ChevronDown v-else :size="14" />
          <span>{{ showRaw ? 'Hide raw WHOIS response' : 'Show raw WHOIS response' }}</span>
        </button>
        <pre v-if="showRaw" class="whois-raw dns-mono">{{ result.raw }}</pre>
      </div>
    </template>
  </section>
</template>
