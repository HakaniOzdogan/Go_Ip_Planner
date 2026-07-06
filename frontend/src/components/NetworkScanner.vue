<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { ChevronDown, ChevronRight, ChevronUp, Clock, Radar, Wifi, WifiOff, X } from '@lucide/vue'
import { streamNetworkScan } from '../services/networkScanApi'
import { commonPorts } from '../data/commonPorts'
import { downloadBlob } from '../utils/download'
import type { NetworkHostResult, NetworkScanResult } from '../types/networkScan'

const MAX_PORTS = 100

const targets = ref('192.168.1.0/24')
const includePorts = ref(false)
const customPorts = ref('')
const showOnlyAlive = ref(true)
const loading = ref(false)
const error = ref('')
const result = ref<NetworkScanResult | null>(null)
const progress = ref<{ scanned: number; total: number } | null>(null)

let stopStream: (() => void) | null = null

const displayedHosts = computed(() => {
  if (!result.value) return []
  return showOnlyAlive.value ? result.value.results.filter((host) => host.alive) : result.value.results
})

// Ports were requested for this scan (custom and/or common), independent of
// whatever the includePorts checkbox is currently set to — the checkbox may
// have been toggled after the scan that produced the results on screen.
const hasPortData = computed(() => displayedHosts.value.some((host) => host.ports?.length))

type SortKey = 'host' | 'status' | 'hostname' | 'vendor' | 'responseTimeMs' | 'ports'
const sortKey = ref<SortKey>('host')
const sortDir = ref<'asc' | 'desc'>('asc')

function ipToNumber(ip: string): number {
  const parts = ip.split('.').map(Number)
  if (parts.length !== 4 || parts.some((n) => Number.isNaN(n))) return 0
  return ((parts[0] << 24) | (parts[1] << 16) | (parts[2] << 8) | parts[3]) >>> 0
}

function toggleSort(key: SortKey) {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortKey.value = key
    sortDir.value = 'asc'
  }
}

const sortedHosts = computed(() => {
  const dir = sortDir.value === 'asc' ? 1 : -1
  return [...displayedHosts.value].sort((a, b) => {
    switch (sortKey.value) {
      case 'host':
        return (ipToNumber(a.host) - ipToNumber(b.host)) * dir
      case 'status':
        return (Number(a.alive) - Number(b.alive)) * dir
      case 'hostname':
        return (a.hostname ?? '').localeCompare(b.hostname ?? '') * dir
      case 'vendor':
        return (a.vendor ?? '').localeCompare(b.vendor ?? '') * dir
      case 'responseTimeMs':
        return ((a.responseTimeMs ?? Infinity) - (b.responseTimeMs ?? Infinity)) * dir
      case 'ports':
        return (openPortCount(a) - openPortCount(b)) * dir
      default:
        return 0
    }
  })
})

const progressPercent = computed(() => {
  if (!progress.value || progress.value.total === 0) return 0
  return Math.round((progress.value.scanned / progress.value.total) * 100)
})

// Accepts "22,80" or "8000-8010" segments, comma-separated — same spirit as
// the Targets field's own shorthand grammar, just for ports instead of IPs.
function parsePortList(value: string): number[] {
  const ports = new Set<number>()
  for (const raw of value.split(',')) {
    const segment = raw.trim()
    if (!segment) continue

    const dash = segment.indexOf('-')
    if (dash >= 0) {
      const start = Number(segment.slice(0, dash).trim())
      const end = Number(segment.slice(dash + 1).trim())
      if (!Number.isInteger(start) || !Number.isInteger(end)) continue
      if (start < 1 || end > 65535 || end < start) continue
      for (let port = start; port <= end; port++) ports.add(port)
    } else {
      const port = Number(segment)
      if (!Number.isInteger(port) || port < 1 || port > 65535) continue
      ports.add(port)
    }
  }
  return [...ports]
}

const customPortList = computed(() => parsePortList(customPorts.value))

const resolvedPorts = computed(() => {
  const ports = new Set<number>(customPortList.value)
  if (includePorts.value) {
    for (const p of commonPorts.map((p) => p.port)) ports.add(p)
  }
  return [...ports]
})

const portLimitExceeded = computed(() => resolvedPorts.value.length > MAX_PORTS)

function submit() {
  if (portLimitExceeded.value) return
  stopStream?.()

  loading.value = true
  error.value = ''
  progress.value = { scanned: 0, total: 0 }
  result.value = { targets: targets.value.trim(), hostsScanned: 0, aliveCount: 0, results: [] }

  stopStream = streamNetworkScan(
    {
      targets: targets.value.trim(),
      ports: resolvedPorts.value.length ? resolvedPorts.value : undefined,
    },
    {
      onHost(event) {
        // Hosts arrive in whichever order they finish responding in, not
        // in address order — that's the point of streaming, and it mirrors
        // how Advanced IP Scanner fills its table in live.
        result.value!.results.push(event.host)
        result.value!.hostsScanned = event.scanned
        result.value!.aliveCount = event.alive
        progress.value = { scanned: event.scanned, total: event.total }
      },
      onUpdate(event) {
        // A host already reported as dead just resolved via ARP — fix that
        // row in place rather than appending a duplicate.
        const index = result.value!.results.findIndex((host) => host.host === event.host.host)
        if (index !== -1) {
          result.value!.results[index] = event.host
        } else {
          result.value!.results.push(event.host)
        }
        result.value!.aliveCount = event.alive
      },
      onDone(final) {
        result.value = final
        progress.value = null
        loading.value = false
      },
      onError(message) {
        error.value = message
        progress.value = null
        loading.value = false
      },
    },
  )
}

function cancelScan() {
  stopStream?.()
  stopStream = null
  loading.value = false
  progress.value = null
}

onUnmounted(() => stopStream?.())

function openPortCount(host: NetworkHostResult): number {
  return host.ports?.filter((p) => p.status === 'open').length ?? 0
}

function csvField(value: string): string {
  return /[",\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value
}

// Exports exactly what's on screen right now (current filter + sort order),
// not the raw unfiltered scan result — "what you see is what you get".
function exportCsv() {
  const header = ['Host', 'Status', 'Hostname', 'Mac', 'Vendor', 'DeviceType', 'ResponseMs', 'OpenPorts']
  const rows = sortedHosts.value.map((host) =>
    [
      host.host,
      host.alive ? 'alive' : 'no response',
      host.hostname ?? '',
      host.mac ?? '',
      host.vendor ?? '',
      host.deviceType ?? '',
      host.responseTimeMs?.toString() ?? '',
      host.ports?.length ? String(openPortCount(host)) : '',
    ]
      .map(csvField)
      .join(','),
  )
  downloadBlob('network-scan.csv', [header.join(','), ...rows].join('\n'), 'text/csv')
}

function exportJson() {
  downloadBlob('network-scan.json', JSON.stringify(sortedHosts.value, null, 2), 'application/json')
}

const expandedHosts = ref<Set<string>>(new Set())

function toggleExpand(host: string) {
  const next = new Set(expandedHosts.value)
  if (next.has(host)) {
    next.delete(host)
  } else {
    next.add(host)
  }
  expandedHosts.value = next
}
</script>

<template>
  <section class="panel network-scanner">
    <div class="panel-title">
      <Radar :size="18" />
      <h2>Network Scanner</h2>
    </div>

    <form @submit.prevent="submit">
      <label class="field">
        <span>Targets</span>
        <input
          v-model="targets"
          autocomplete="off"
          placeholder="192.168.1.0/24, 172.19.128.1-172.19.143.254, 10.0.0.1-254"
        />
      </label>

      <label class="check-row">
        <input v-model="includePorts" type="checkbox" />
        <span>Also scan common ports (slower)</span>
      </label>

      <label class="field">
        <span>Custom ports (optional)</span>
        <input v-model="customPorts" autocomplete="off" placeholder="8000-8010, 9000" />
      </label>
      <p v-if="portLimitExceeded" class="inline-error">
        {{ resolvedPorts.length }} ports selected — please stay at or under {{ MAX_PORTS }}.
      </p>

      <div class="button-row">
        <button
          class="primary-button full-width"
          type="submit"
          :disabled="!targets.trim() || loading || portLimitExceeded"
        >
          <Radar :size="16" />
          <span>{{ loading ? 'Scanning' : 'Scan Network' }}</span>
        </button>
        <button v-if="loading" class="danger-button" type="button" @click="cancelScan">
          <X :size="16" />
          <span>Cancel</span>
        </button>
      </div>
      <div
        v-if="loading && progress"
        class="progress-bar"
        role="progressbar"
        :aria-valuenow="progress.scanned"
        :aria-valuemin="0"
        :aria-valuemax="progress.total"
      >
        <div class="progress-bar-fill" :style="{ width: progressPercent + '%' }"></div>
      </div>
      <p v-if="loading && progress" class="field-hint">
        {{ progress.scanned }} / {{ progress.total || '…' }} hosts checked ({{ progressPercent }}%)
      </p>
      <p v-else class="field-hint">
        Comma-separate multiple targets. CIDR ("a.b.c.d/n"), full range ("a.b.c.d-e.f.g.h") or
        last-octet shorthand ("a.b.c.1-254") — up to 8192 addresses combined. Ranges are scanned
        one at a time, in the order listed.
      </p>
    </form>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <div v-if="result" class="network-scan-summary">
      <span class="network-scan-count"><strong>{{ result.aliveCount }}</strong> / {{ result.hostsScanned }} hosts alive</span>
      <label class="check-row inline">
        <input v-model="showOnlyAlive" type="checkbox" />
        <span>Show alive hosts only</span>
      </label>
      <div v-if="sortedHosts.length" class="button-row">
        <button class="secondary-button" type="button" @click="exportCsv">Export CSV</button>
        <button class="secondary-button" type="button" @click="exportJson">Export JSON</button>
      </div>
    </div>

    <div v-if="result" class="table-scroll">
      <table v-if="sortedHosts.length" class="subnet-table network-scan-table">
        <thead>
          <tr>
            <th class="sortable-th" @click="toggleSort('host')">
              <span class="sortable-th-inner">
                Host
                <ChevronUp v-if="sortKey === 'host' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'host' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th class="sortable-th" @click="toggleSort('status')">
              <span class="sortable-th-inner">
                Status
                <ChevronUp v-if="sortKey === 'status' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'status' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th class="sortable-th" @click="toggleSort('hostname')">
              <span class="sortable-th-inner">
                Hostname
                <ChevronUp v-if="sortKey === 'hostname' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'hostname' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th class="sortable-th" @click="toggleSort('vendor')">
              <span class="sortable-th-inner">
                Device
                <ChevronUp v-if="sortKey === 'vendor' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'vendor' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th class="sortable-th" @click="toggleSort('responseTimeMs')">
              <span class="sortable-th-inner">
                Response
                <ChevronUp v-if="sortKey === 'responseTimeMs' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'responseTimeMs' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th v-if="hasPortData" class="sortable-th" @click="toggleSort('ports')">
              <span class="sortable-th-inner">
                Open Ports
                <ChevronUp v-if="sortKey === 'ports' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'ports' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-for="host in sortedHosts" :key="host.host">
            <tr>
              <td class="network-scan-host">{{ host.host }}</td>
              <td>
                <span class="host-status" :class="host.alive ? 'alive' : 'dead'">
                  <Wifi v-if="host.alive" :size="14" />
                  <WifiOff v-else :size="14" />
                  {{ host.alive ? 'Alive' : 'No response' }}
                </span>
              </td>
              <td>{{ host.hostname || '—' }}</td>
              <td>
                <span v-if="host.vendor || host.mac || host.deviceType" class="device-cell">
                  <span class="device-vendor-row">
                    <span v-if="host.vendor">{{ host.vendor }}</span>
                    <span v-if="host.deviceType" class="device-type-badge" title="Best guess, not verified">
                      {{ host.deviceType }}
                    </span>
                  </span>
                  <span v-if="host.mac" class="device-mac">{{ host.mac }}</span>
                </span>
                <span v-else>—</span>
              </td>
              <td>
                <span v-if="host.responseTimeMs !== undefined" class="response-time">
                  <Clock :size="12" /> {{ host.responseTimeMs }} ms
                </span>
                <span v-else>—</span>
              </td>
              <td v-if="hasPortData">
                <button
                  v-if="host.ports?.length"
                  type="button"
                  class="expand-toggle"
                  @click="toggleExpand(host.host)"
                >
                  <ChevronDown v-if="expandedHosts.has(host.host)" :size="14" />
                  <ChevronRight v-else :size="14" />
                  {{ openPortCount(host) }} open
                </button>
                <span v-else>—</span>
              </td>
            </tr>
            <tr v-if="expandedHosts.has(host.host) && host.ports?.length" class="expanded-row">
              <td :colspan="hasPortData ? 6 : 5">
                <div class="port-scan-grid">
                  <div v-for="item in host.ports" :key="item.port" class="port-scan-item" :class="item.status">
                    <span class="port-scan-port">{{ item.port }}</span>
                    <span class="port-scan-status">{{ item.status }}</span>
                  </div>
                </div>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
      <p v-else class="empty-state">No hosts match this filter.</p>
    </div>
  </section>
</template>
