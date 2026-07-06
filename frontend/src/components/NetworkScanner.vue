<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { Clock, Radar, Wifi, WifiOff } from '@lucide/vue'
import { streamNetworkScan } from '../services/networkScanApi'
import { commonPorts } from '../data/commonPorts'
import type { NetworkHostResult, NetworkScanResult } from '../types/networkScan'

const targets = ref('192.168.1.0/24')
const includePorts = ref(false)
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

const progressPercent = computed(() => {
  if (!progress.value || progress.value.total === 0) return 0
  return Math.round((progress.value.scanned / progress.value.total) * 100)
})

function submit() {
  stopStream?.()

  loading.value = true
  error.value = ''
  progress.value = { scanned: 0, total: 0 }
  result.value = { targets: targets.value.trim(), hostsScanned: 0, aliveCount: 0, results: [] }

  stopStream = streamNetworkScan(
    {
      targets: targets.value.trim(),
      ports: includePorts.value ? commonPorts.map((p) => p.port) : undefined,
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

onUnmounted(() => stopStream?.())

function openPortCount(host: NetworkHostResult): number {
  return host.ports?.filter((p) => p.status === 'open').length ?? 0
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

      <button class="primary-button full-width" type="submit" :disabled="!targets.trim() || loading">
        <Radar :size="16" />
        <span>{{ loading ? 'Scanning' : 'Scan Network' }}</span>
      </button>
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
    </div>

    <div v-if="result" class="table-scroll">
      <table v-if="displayedHosts.length" class="subnet-table network-scan-table">
        <thead>
          <tr>
            <th>Host</th>
            <th>Status</th>
            <th>Hostname</th>
            <th>Response</th>
            <th v-if="includePorts">Open Ports</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="host in displayedHosts" :key="host.host">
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
              <span v-if="host.responseTimeMs !== undefined" class="response-time">
                <Clock :size="12" /> {{ host.responseTimeMs }} ms
              </span>
              <span v-else>—</span>
            </td>
            <td v-if="includePorts">
              <span v-if="host.ports?.length">{{ openPortCount(host) }} open</span>
              <span v-else>—</span>
            </td>
          </tr>
        </tbody>
      </table>
      <p v-else class="empty-state">No hosts match this filter.</p>
    </div>
  </section>
</template>
