<script setup lang="ts">
import { ref } from 'vue'
import { CircleCheck, CircleX, Plug, ShieldAlert } from '@lucide/vue'
import { checkPort, PortCheckApiError } from '../services/portCheckApi'
import type { PortCheckResult, PortStatus } from '../types/portCheck'

const host = ref('')
const port = ref(80)
const loading = ref(false)
const error = ref('')
const result = ref<PortCheckResult | null>(null)

const shortcuts = [
  { label: 'FTP', port: 21 },
  { label: 'SSH', port: 22 },
  { label: 'SMTP', port: 25 },
  { label: 'DNS', port: 53 },
  { label: 'HTTP', port: 80 },
  { label: 'HTTPS', port: 443 },
  { label: 'MySQL', port: 3306 },
  { label: 'Minecraft', port: 25565 },
]

const statusLabels: Record<PortStatus, string> = {
  open: 'Open — a service is listening on this port.',
  closed: 'Closed — host is reachable, nothing is listening.',
  filtered: 'Filtered — no response, likely blocked by a firewall.',
}

async function submit() {
  loading.value = true
  error.value = ''
  result.value = null
  try {
    result.value = await checkPort({ host: host.value.trim(), port: port.value })
  } catch (err) {
    error.value = err instanceof PortCheckApiError ? err.message : 'Port check failed.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="panel port-checker">
    <div class="panel-title">
      <Plug :size="18" />
      <h2>Port Checker</h2>
    </div>

    <form @submit.prevent="submit">
      <label class="field">
        <span>Host / IP</span>
        <input v-model="host" autocomplete="off" placeholder="192.168.1.1" />
      </label>

      <label class="field">
        <span>Port</span>
        <input v-model.number="port" type="number" min="1" max="65535" placeholder="80" />
      </label>

      <div class="button-row">
        <button
          v-for="shortcut in shortcuts"
          :key="shortcut.port"
          class="secondary-button"
          type="button"
          @click="port = shortcut.port"
        >
          {{ shortcut.label }}
        </button>
      </div>

      <button class="primary-button full-width" type="submit" :disabled="!host.trim() || loading">
        <Plug :size="16" />
        <span>{{ loading ? 'Checking' : 'Check Port' }}</span>
      </button>
    </form>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <div v-if="result" class="port-result" :class="result.status">
      <CircleCheck v-if="result.status === 'open'" :size="20" />
      <CircleX v-else-if="result.status === 'closed'" :size="20" />
      <ShieldAlert v-else :size="20" />
      <div>
        <strong>{{ result.host }}:{{ result.port }}</strong>
        <span>{{ statusLabels[result.status] }}</span>
      </div>
    </div>
  </section>
</template>
