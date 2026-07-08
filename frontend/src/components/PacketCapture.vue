<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ChevronDown, ChevronUp, Radio, Wifi, X } from '@lucide/vue'
import { listInterfaces, streamActivity, streamCapture } from '../services/packetCaptureApi'
import type { InterfaceActivity, NetworkInterfaceInfo, PacketInfo } from '../types/packetCapture'

const MAX_PACKETS = 500
const ACTIVITY_HISTORY_LENGTH = 20

// maxHeight mirrors the notes sidebar's rendered height (measured by the
// parent via ResizeObserver) so this panel never grows the page taller as
// packets accumulate — it scrolls its own list/table internally instead.
const props = defineProps<{ maxHeight?: number | null }>()
const panelStyle = computed(() => (props.maxHeight ? { maxHeight: `${props.maxHeight}px` } : {}))

const interfaces = ref<NetworkInterfaceInfo[]>([])
const selectedInterface = ref('')
const filter = ref('')
const capturing = ref(false)
const error = ref('')
const packets = ref<PacketInfo[]>([])

type ActivityState = { history: number[]; live: boolean; unavailable: boolean }
const activityByInterface = ref<Record<string, ActivityState>>({})

let stopStream: (() => void) | null = null
let stopActivityStream: (() => void) | null = null

type SortKey = 'number' | 'timestamp' | 'protocol' | 'length'
const sortKey = ref<SortKey>('number')
const sortDir = ref<'asc' | 'desc'>('asc')

function toggleSort(key: SortKey) {
  if (sortKey.value === key) {
    sortDir.value = sortDir.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortKey.value = key
    sortDir.value = 'asc'
  }
}

const sortedPackets = computed(() => {
  const dir = sortDir.value === 'asc' ? 1 : -1
  return [...packets.value].sort((a, b) => {
    switch (sortKey.value) {
      case 'timestamp':
        return a.timestamp.localeCompare(b.timestamp) * dir
      case 'protocol':
        return a.protocol.localeCompare(b.protocol) * dir
      case 'length':
        return (a.length - b.length) * dir
      default:
        return (a.number - b.number) * dir
    }
  })
})

function endpoint(ip?: string, port?: number): string {
  if (!ip) return '—'
  return port ? `${ip}:${port}` : ip
}

const activeInterface = computed(() => interfaces.value.find((i) => i.name === selectedInterface.value))

// sparklinePoints turns an interface's rolling packets/sec history into an
// SVG <polyline> points string, auto-scaled to its own recent max — the same
// per-interface auto-scaling Wireshark's own start-screen sparklines use.
function sparklinePoints(name: string): string {
  const state = activityByInterface.value[name]
  if (!state || state.history.length < 2) return ''
  const max = Math.max(1, ...state.history)
  const stepX = 60 / (state.history.length - 1)
  return state.history
    .map((value, i) => {
      const x = i * stepX
      const y = 19 - (value / max) * 17
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')
}

function startActivityStream() {
  stopActivityStream?.()
  stopActivityStream = streamActivity({
    onActivity(activities: InterfaceActivity[]) {
      for (const item of activities) {
        if (item.unavailable) {
          activityByInterface.value[item.interface] = { history: [], live: false, unavailable: true }
          continue
        }
        const existing = activityByInterface.value[item.interface]
        const history = existing ? [...existing.history, item.packetsPerSecond] : [item.packetsPerSecond]
        if (history.length > ACTIVITY_HISTORY_LENGTH) {
          history.splice(0, history.length - ACTIVITY_HISTORY_LENGTH)
        }
        activityByInterface.value[item.interface] = { history, live: item.live, unavailable: false }
      }
    },
    // The sparkline is a nice-to-have next to the interface list — if it
    // drops, that's not worth surfacing as an error banner over the whole panel.
  })
}

function stopActivityStreamHandle() {
  stopActivityStream?.()
  stopActivityStream = null
}

function startCaptureOn(iface: NetworkInterfaceInfo) {
  selectedInterface.value = iface.name
  startCapture()
}

function startCapture() {
  if (!selectedInterface.value) return
  stopStream?.()
  stopActivityStreamHandle()

  capturing.value = true
  error.value = ''
  packets.value = []

  stopStream = streamCapture(
    { interface: selectedInterface.value, filter: filter.value },
    {
      onPacket(event) {
        packets.value.push(event.packet)
        if (packets.value.length > MAX_PACKETS) {
          packets.value.splice(0, packets.value.length - MAX_PACKETS)
        }
      },
      onStopped(message) {
        capturing.value = false
        packets.value = []
        if (message) error.value = message
        startActivityStream()
      },
      onError(message) {
        error.value = message
        capturing.value = false
        packets.value = []
        startActivityStream()
      },
    },
  )
}

function stopCapture() {
  stopStream?.()
  stopStream = null
  capturing.value = false
  packets.value = []
  startActivityStream()
}

onMounted(async () => {
  try {
    interfaces.value = await listInterfaces()
    const withAddress = interfaces.value.find((i) => i.addresses?.length)
    selectedInterface.value = (withAddress ?? interfaces.value[0])?.name ?? ''
  } catch {
    error.value = 'Could not load network interfaces.'
  }
  startActivityStream()
})

onUnmounted(() => {
  stopStream?.()
  stopActivityStreamHandle()
})
</script>

<template>
  <section class="panel packet-capture" :style="panelStyle">
    <div class="panel-title">
      <Radio :size="18" />
      <h2>Packet Capture</h2>
    </div>

    <label class="field">
      <span>Capture filter (optional)</span>
      <input v-model="filter" autocomplete="off" placeholder="tcp port 443" :disabled="capturing" />
    </label>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <!-- Before capturing: a Wireshark-style clickable interface list — pick
         one and capture starts immediately, no separate "Start" button. -->
    <div v-if="!capturing" class="capture-interface-list">
      <button
        v-for="iface in interfaces"
        :key="iface.name"
        type="button"
        class="capture-interface-row"
        @click="startCaptureOn(iface)"
      >
        <Wifi :size="16" />
        <span class="capture-interface-desc">{{ iface.description }}</span>
        <span v-if="iface.addresses?.length" class="capture-interface-addr">{{ iface.addresses[0] }}</span>

        <span v-if="activityByInterface[iface.name]?.unavailable" class="capture-activity-text muted">
          No data
        </span>
        <span v-else class="capture-activity">
          <svg
            v-if="sparklinePoints(iface.name)"
            class="capture-activity-sparkline"
            viewBox="0 0 60 20"
            preserveAspectRatio="none"
          >
            <polyline :points="sparklinePoints(iface.name)" />
          </svg>
          <span class="capture-activity-dot" :class="{ live: activityByInterface[iface.name]?.live }" />
          <span class="capture-activity-text" :class="{ live: activityByInterface[iface.name]?.live }">
            {{ activityByInterface[iface.name]?.live ? 'Live' : 'Idle' }}
          </span>
        </span>
      </button>
      <p v-if="!interfaces.length" class="empty-state">Loading interfaces…</p>
    </div>

    <div v-else class="ssl-summary">
      <div class="ssl-summary-row">
        <span class="ssl-host">{{ activeInterface?.description ?? selectedInterface }}</span>
        <button class="danger-button" type="button" @click="stopCapture">
          <X :size="16" />
          <span>Stop</span>
        </button>
      </div>
      <span class="network-scan-count"><strong>{{ packets.length }}</strong> packets shown (last {{ MAX_PACKETS }} kept)</span>
    </div>

    <div v-if="packets.length" class="table-scroll">
      <table class="subnet-table network-scan-table">
        <thead>
          <tr>
            <th class="sortable-th" @click="toggleSort('number')">
              <span class="sortable-th-inner">
                No.
                <ChevronUp v-if="sortKey === 'number' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'number' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th class="sortable-th" @click="toggleSort('timestamp')">
              <span class="sortable-th-inner">
                Time
                <ChevronUp v-if="sortKey === 'timestamp' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'timestamp' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th>Source</th>
            <th>Destination</th>
            <th class="sortable-th" @click="toggleSort('protocol')">
              <span class="sortable-th-inner">
                Protocol
                <ChevronUp v-if="sortKey === 'protocol' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'protocol' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th class="sortable-th" @click="toggleSort('length')">
              <span class="sortable-th-inner">
                Length
                <ChevronUp v-if="sortKey === 'length' && sortDir === 'asc'" :size="13" class="sort-icon" />
                <ChevronDown v-if="sortKey === 'length' && sortDir === 'desc'" :size="13" class="sort-icon" />
              </span>
            </th>
            <th>Info</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="pkt in sortedPackets" :key="pkt.number">
            <td class="network-scan-host">{{ pkt.number }}</td>
            <td>{{ pkt.timestamp }}</td>
            <td>{{ endpoint(pkt.srcIp, pkt.srcPort) }}</td>
            <td>{{ endpoint(pkt.dstIp, pkt.dstPort) }}</td>
            <td>{{ pkt.protocol }}</td>
            <td>{{ pkt.length }}</td>
            <td>{{ pkt.info || '—' }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else-if="capturing" class="empty-state">Waiting for packets…</p>
  </section>
</template>
