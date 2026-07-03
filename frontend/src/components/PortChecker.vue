<script setup lang="ts">
import { ref } from 'vue'
import { CircleCheck, CircleX, ListChecks, Plug, ScanLine, ShieldAlert, Star, X } from '@lucide/vue'
import { checkPort, scanPorts, PortCheckApiError } from '../services/portCheckApi'
import type { PortCheckResult, PortScanResult, PortStatus } from '../types/portCheck'

const MY_PORTS_STORAGE_KEY = 'portChecker.myPorts'

const host = ref('')
const port = ref(80)
const loading = ref(false)
const error = ref('')
const result = ref<PortCheckResult | null>(null)

const scanLoading = ref(false)
const scanError = ref('')
const scanResult = ref<PortScanResult | null>(null)

const myPorts = ref<number[]>(loadMyPorts())
const myPortsLoading = ref(false)
const myPortsError = ref('')
const myPortsResult = ref<PortScanResult | null>(null)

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

async function scan() {
  scanLoading.value = true
  scanError.value = ''
  scanResult.value = null
  try {
    scanResult.value = await scanPorts(host.value.trim())
  } catch (err) {
    scanError.value = err instanceof PortCheckApiError ? err.message : 'Port scan failed.'
  } finally {
    scanLoading.value = false
  }
}

function loadMyPorts(): number[] {
  try {
    const raw = localStorage.getItem(MY_PORTS_STORAGE_KEY)
    const parsed = raw ? JSON.parse(raw) : []
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

function saveMyPorts() {
  localStorage.setItem(MY_PORTS_STORAGE_KEY, JSON.stringify(myPorts.value))
}

function addCurrentPortToMyPorts() {
  if (!port.value || myPorts.value.includes(port.value)) return
  myPorts.value = [...myPorts.value, port.value].sort((a, b) => a - b)
  saveMyPorts()
}

function removeFromMyPorts(target: number) {
  myPorts.value = myPorts.value.filter((p) => p !== target)
  saveMyPorts()
}

async function checkMyPorts() {
  myPortsLoading.value = true
  myPortsError.value = ''
  myPortsResult.value = null
  try {
    myPortsResult.value = await scanPorts(host.value.trim(), myPorts.value)
  } catch (err) {
    myPortsError.value = err instanceof PortCheckApiError ? err.message : 'Port scan failed.'
  } finally {
    myPortsLoading.value = false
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
        <div class="field-with-action">
          <input v-model.number="port" type="number" min="1" max="65535" placeholder="80" />
          <button
            type="button"
            class="icon-button"
            title="Mark this port"
            :disabled="!port || myPorts.includes(port)"
            @click="addCurrentPortToMyPorts"
          >
            <Star :size="16" />
          </button>
        </div>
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

      <button
        class="secondary-button full-width"
        type="button"
        :disabled="!host.trim() || scanLoading"
        @click="scan"
      >
        <ScanLine :size="16" />
        <span>{{ scanLoading ? 'Scanning' : 'Scan Common Ports' }}</span>
      </button>

      <div class="my-ports">
        <span class="my-ports-label">My Ports</span>
        <p v-if="!myPorts.length" class="empty-state">
          No marked ports yet — use the star button next to Port to add one.
        </p>
        <div v-else class="my-ports-chips">
          <span v-for="p in myPorts" :key="p" class="my-port-chip">
            {{ p }}
            <button type="button" title="Remove" @click="removeFromMyPorts(p)">
              <X :size="12" />
            </button>
          </span>
        </div>
        <button
          v-if="myPorts.length"
          class="secondary-button full-width"
          type="button"
          :disabled="!host.trim() || myPortsLoading"
          @click="checkMyPorts"
        >
          <ListChecks :size="16" />
          <span>{{ myPortsLoading ? 'Checking' : 'Check My Ports' }}</span>
        </button>
      </div>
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

    <p v-if="scanError" class="inline-error">{{ scanError }}</p>

    <div v-if="scanResult" class="port-scan-grid">
      <div v-for="item in scanResult.results" :key="item.port" class="port-scan-item" :class="item.status">
        <span class="port-scan-port">{{ item.port }}</span>
        <span class="port-scan-status">{{ item.status }}</span>
      </div>
    </div>

    <p v-if="myPortsError" class="inline-error">{{ myPortsError }}</p>

    <div v-if="myPortsResult" class="port-scan-grid">
      <div v-for="item in myPortsResult.results" :key="item.port" class="port-scan-item" :class="item.status">
        <span class="port-scan-port">{{ item.port }}</span>
        <span class="port-scan-status">{{ item.status }}</span>
      </div>
    </div>
  </section>
</template>
