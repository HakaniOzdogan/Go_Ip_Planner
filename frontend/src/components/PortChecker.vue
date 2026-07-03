<script setup lang="ts">
import { computed, ref } from 'vue'
import { CircleCheck, CircleX, ListChecks, Plug, ScanLine, ShieldAlert, Star, X } from '@lucide/vue'
import { checkPort, scanPorts, PortCheckApiError } from '../services/portCheckApi'
import { commonPorts, portCategoryOrder, type PortCategory } from '../data/commonPorts'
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

const statusLabels: Record<PortStatus, string> = {
  open: 'Open — a service is listening on this port.',
  closed: 'Closed — host is reachable, nothing is listening.',
  filtered: 'Filtered — no response, likely blocked by a firewall.',
}

const statusFilters: ('all' | PortStatus)[] = ['all', 'open', 'closed', 'filtered']
const statusFilterLabels: Record<'all' | PortStatus, string> = {
  all: 'All',
  open: 'Open',
  closed: 'Closed',
  filtered: 'Filtered',
}
const resultStatusFilter = ref<'all' | PortStatus>('all')
const resultQuery = ref('')

const portCategoryMap = new Map(commonPorts.map((p) => [p.port, p.category]))
const resultCategoryFilters: ('All' | PortCategory)[] = ['All', ...portCategoryOrder]
const resultCategory = ref<'All' | PortCategory>('All')

function filterResults(items: PortCheckResult[] | undefined): PortCheckResult[] {
  if (!items) return []
  const q = resultQuery.value.trim()
  return items.filter((item) => {
    if (resultStatusFilter.value !== 'all' && item.status !== resultStatusFilter.value) return false
    if (resultCategory.value !== 'All' && portCategoryMap.get(item.port) !== resultCategory.value) return false
    if (q && !String(item.port).includes(q)) return false
    return true
  })
}

const filteredScanResults = computed(() => filterResults(scanResult.value?.results))
const filteredMyPortsResults = computed(() => filterResults(myPortsResult.value?.results))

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
        <input v-model="host" autocomplete="off" placeholder="192.168.1.1 or example.com" />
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

    <div v-if="scanResult || myPortsResult" class="filter-bar">
      <input v-model="resultQuery" class="filter-search" type="text" placeholder="Search port..." />
      <div class="filter-chips">
        <button
          v-for="status in statusFilters"
          :key="status"
          type="button"
          class="secondary-button"
          :class="{ active: resultStatusFilter === status }"
          @click="resultStatusFilter = status"
        >
          {{ statusFilterLabels[status] }}
        </button>
      </div>
      <div class="filter-chips">
        <button
          v-for="cat in resultCategoryFilters"
          :key="cat"
          type="button"
          class="secondary-button"
          :class="{ active: resultCategory === cat }"
          @click="resultCategory = cat"
        >
          {{ cat }}
        </button>
      </div>
    </div>

    <p v-if="scanError" class="inline-error">{{ scanError }}</p>

    <div v-if="scanResult">
      <p v-if="!filteredScanResults.length" class="empty-state">No ports match this filter.</p>
      <div v-else class="port-scan-grid">
        <div v-for="item in filteredScanResults" :key="item.port" class="port-scan-item" :class="item.status">
          <span class="port-scan-port">{{ item.port }}</span>
          <span class="port-scan-status">{{ item.status }}</span>
        </div>
      </div>
    </div>

    <p v-if="myPortsError" class="inline-error">{{ myPortsError }}</p>

    <div v-if="myPortsResult">
      <p v-if="!filteredMyPortsResults.length" class="empty-state">No ports match this filter.</p>
      <div v-else class="port-scan-grid">
        <div v-for="item in filteredMyPortsResults" :key="item.port" class="port-scan-item" :class="item.status">
          <span class="port-scan-port">{{ item.port }}</span>
          <span class="port-scan-status">{{ item.status }}</span>
        </div>
      </div>
    </div>
  </section>
</template>
