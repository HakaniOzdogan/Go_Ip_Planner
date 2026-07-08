<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Radar, Radio, Send } from '@lucide/vue'
import { listInterfaces } from '../services/packetCaptureApi'
import { streamNetworkScan } from '../services/networkScanApi'
import { streamSend } from '../services/packetSenderApi'
import type { NetworkInterfaceInfo, PacketInfo } from '../types/packetCapture'
import type { NetworkHostResult } from '../types/networkScan'
import type { PacketProtocol, TcpFlag } from '../types/packetSender'

const PROTOCOLS: PacketProtocol[] = ['tcp', 'udp']
const TCP_FLAGS: TcpFlag[] = ['SYN', 'ACK', 'FIN', 'RST', 'PSH', 'URG']

const interfaces = ref<NetworkInterfaceInfo[]>([])
const selectedInterface = ref('')
const protocol = ref<PacketProtocol>('tcp')
const dstIp = ref('')
const dstPort = ref<number | null>(null)
const srcPort = ref<number | null>(null)
const flagState = ref<Record<TcpFlag, boolean>>({
  SYN: true,
  ACK: false,
  FIN: false,
  RST: false,
  PSH: false,
  URG: false,
})
const seq = ref<number | null>(null)
const ack = ref<number | null>(null)
const payload = ref('')

const sending = ref(false)
const waitingForReply = ref(false)
const error = ref('')
const timeoutMessage = ref('')
const sentPacket = ref<PacketInfo | null>(null)
const replies = ref<PacketInfo[]>([])

let stopStream: (() => void) | null = null

const canSend = computed(() => !!selectedInterface.value && !!dstIp.value.trim() && !!dstPort.value && !sending.value)

const selectedIface = computed(() => interfaces.value.find((i) => i.name === selectedInterface.value))

// subnetBroadcast computes the directed broadcast address (e.g.
// 192.168.30.0/24 -> 192.168.30.255) from the selected interface's own CIDR,
// so the user doesn't have to work it out and type it by hand.
const subnetBroadcast = computed(() => {
  const cidr = selectedIface.value?.cidr
  if (!cidr) return null
  const [ip, prefixStr] = cidr.split('/')
  const prefix = Number(prefixStr)
  const octets = ip?.split('.').map(Number) ?? []
  if (octets.length !== 4 || octets.some((o) => Number.isNaN(o)) || Number.isNaN(prefix) || prefix < 0 || prefix > 32) {
    return null
  }
  const ipInt = ((octets[0] << 24) | (octets[1] << 16) | (octets[2] << 8) | octets[3]) >>> 0
  const maskInt = prefix === 0 ? 0 : (0xffffffff << (32 - prefix)) >>> 0
  const bcastInt = (ipInt | (~maskInt >>> 0)) >>> 0
  return [(bcastInt >>> 24) & 0xff, (bcastInt >>> 16) & 0xff, (bcastInt >>> 8) & 0xff, bcastInt & 0xff].join('.')
})

const scanningDevices = ref(false)
const deviceScanProgress = ref<{ scanned: number; total: number } | null>(null)
const deviceScanError = ref('')
const devices = ref<NetworkHostResult[]>([])

let stopDeviceScan: (() => void) | null = null

// Switching interfaces means the previous device list belongs to a
// different subnet — clear it so a stale IP from another network can't be
// picked by mistake.
watch(selectedInterface, () => {
  stopDeviceScan?.()
  scanningDevices.value = false
  deviceScanProgress.value = null
  devices.value = []
})

function scanDevices() {
  const cidr = selectedIface.value?.cidr
  if (!cidr) return
  stopDeviceScan?.()

  scanningDevices.value = true
  deviceScanError.value = ''
  devices.value = []
  deviceScanProgress.value = { scanned: 0, total: 0 }

  stopDeviceScan = streamNetworkScan(
    { targets: cidr },
    {
      onHost(event) {
        if (event.host.alive) devices.value.push(event.host)
        deviceScanProgress.value = { scanned: event.scanned, total: event.total }
      },
      onUpdate(event) {
        if (event.host.alive && !devices.value.some((d) => d.host === event.host.host)) {
          devices.value.push(event.host)
        }
      },
      onDone() {
        scanningDevices.value = false
        deviceScanProgress.value = null
      },
      onError(message) {
        deviceScanError.value = message
        scanningDevices.value = false
        deviceScanProgress.value = null
      },
    },
  )
}

function pickDevice(host: NetworkHostResult) {
  dstIp.value = host.host
}

function toggleFlag(flag: TcpFlag) {
  flagState.value[flag] = !flagState.value[flag]
}

function endpoint(ip?: string, port?: number): string {
  if (!ip) return '—'
  return port ? `${ip}:${port}` : ip
}

function send() {
  if (!canSend.value) return
  stopStream?.()

  sending.value = true
  waitingForReply.value = false
  error.value = ''
  timeoutMessage.value = ''
  sentPacket.value = null
  replies.value = []

  stopStream = streamSend(
    {
      interface: selectedInterface.value,
      protocol: protocol.value,
      dstIp: dstIp.value.trim(),
      dstPort: dstPort.value as number,
      srcPort: srcPort.value ?? undefined,
      flags: protocol.value === 'tcp' ? TCP_FLAGS.filter((flag) => flagState.value[flag]) : undefined,
      seq: seq.value ?? undefined,
      ack: ack.value ?? undefined,
      payload: payload.value.trim() || undefined,
    },
    {
      onSent(packet) {
        sentPacket.value = packet
        waitingForReply.value = true
      },
      onReply(packet) {
        replies.value.push(packet)
      },
      onTimeout(message) {
        waitingForReply.value = false
        sending.value = false
        timeoutMessage.value = message || 'No reply received.'
      },
      onDone() {
        waitingForReply.value = false
        sending.value = false
      },
      onError(message) {
        error.value = message
        waitingForReply.value = false
        sending.value = false
      },
    },
  )
}

onMounted(async () => {
  try {
    interfaces.value = await listInterfaces()
    const withAddress = interfaces.value.find((i) => i.addresses?.length)
    selectedInterface.value = (withAddress ?? interfaces.value[0])?.name ?? ''
  } catch {
    error.value = 'Could not load network interfaces.'
  }
})

onUnmounted(() => {
  stopStream?.()
  stopDeviceScan?.()
})
</script>

<template>
  <section class="panel packet-sender">
    <div class="panel-title">
      <Send :size="18" />
      <h2>Packet Sender</h2>
      <span v-if="selectedIface?.addresses?.length" class="packet-sender-my-ip">
        <span>Your IP</span>
        <strong>{{ selectedIface.addresses[0] }}</strong>
      </span>
    </div>

    <form @submit.prevent="send">
      <label class="field">
        <span>Interface (source, automatic)</span>
        <select v-model="selectedInterface" :disabled="sending">
          <option v-for="iface in interfaces" :key="iface.name" :value="iface.name">
            {{ iface.description }}{{ iface.addresses?.length ? ' — ' + iface.addresses[0] : '' }}
          </option>
        </select>
      </label>

      <div class="filter-chips">
        <button
          v-for="proto in PROTOCOLS"
          :key="proto"
          type="button"
          class="secondary-button"
          :class="{ active: protocol === proto }"
          :disabled="sending"
          @click="protocol = proto"
        >
          {{ proto.toUpperCase() }}
        </button>
      </div>

      <div class="field">
        <span>Devices on this network</span>
        <div class="packet-sender-device-scan">
          <button
            type="button"
            class="secondary-button"
            :disabled="!selectedIface?.cidr || scanningDevices || sending"
            @click="scanDevices"
          >
            <Radar :size="14" />
            <span>{{ scanningDevices ? 'Scanning' : 'Scan network' }}</span>
          </button>
          <span v-if="deviceScanProgress" class="empty-state">
            {{ deviceScanProgress.scanned }} / {{ deviceScanProgress.total }} checked
          </span>
        </div>
        <p v-if="!selectedIface?.cidr" class="empty-state">This interface's subnet couldn't be detected.</p>
        <p v-if="deviceScanError" class="inline-error">{{ deviceScanError }}</p>

        <div v-if="devices.length" class="capture-interface-list packet-sender-device-list">
          <button
            v-for="d in devices"
            :key="d.host"
            type="button"
            class="capture-interface-row"
            :class="{ active: dstIp === d.host }"
            @click="pickDevice(d)"
          >
            <span class="capture-interface-addr">{{ d.host }}</span>
            <span v-if="d.hostname" class="capture-interface-desc">{{ d.hostname }}</span>
            <span v-if="d.vendor || d.mac" class="device-cell">
              <span v-if="d.vendor" class="device-vendor-row">{{ d.vendor }}</span>
              <span v-if="d.mac" class="device-mac">{{ d.mac }}</span>
            </span>
          </button>
        </div>
      </div>

      <label class="field">
        <span>Destination IP</span>
        <div class="field-with-action">
          <input v-model="dstIp" autocomplete="off" placeholder="192.168.1.1" :disabled="sending" />
          <button
            type="button"
            class="icon-button"
            title="Fill with this network's broadcast address"
            :disabled="!subnetBroadcast || sending"
            @click="dstIp = subnetBroadcast as string"
          >
            <Radio :size="16" />
          </button>
        </div>
      </label>

      <label class="field">
        <span>Destination Port</span>
        <input v-model.number="dstPort" type="number" min="1" max="65535" placeholder="80" :disabled="sending" />
      </label>

      <label class="field">
        <span>Source Port (optional)</span>
        <input v-model.number="srcPort" type="number" min="1" max="65535" placeholder="auto" :disabled="sending" />
      </label>

      <template v-if="protocol === 'tcp'">
        <div class="field">
          <span>Flags</span>
          <div class="packet-sender-flags">
            <label v-for="flag in TCP_FLAGS" :key="flag" class="packet-sender-flag">
              <input type="checkbox" :checked="flagState[flag]" :disabled="sending" @change="toggleFlag(flag)" />
              <span>{{ flag }}</span>
            </label>
          </div>
        </div>

        <label class="field">
          <span>Sequence number (optional)</span>
          <input v-model.number="seq" type="number" min="0" placeholder="auto" :disabled="sending" />
        </label>

        <label class="field">
          <span>Ack number (optional)</span>
          <input v-model.number="ack" type="number" min="0" placeholder="auto" :disabled="sending" />
        </label>
      </template>

      <label class="field">
        <span>Payload (optional)</span>
        <textarea
          v-model="payload"
          rows="3"
          placeholder="Raw text to send as the packet's data"
          :disabled="sending"
        ></textarea>
      </label>

      <button class="primary-button full-width" type="submit" :disabled="!canSend">
        <Send :size="16" />
        <span>{{ sending ? 'Sending' : 'Send' }}</span>
      </button>
    </form>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <div v-if="sentPacket" class="ssl-summary">
      <div class="ssl-summary-row">
        <span class="ssl-host">Sent <span class="ssl-protocol-badge">{{ sentPacket.protocol }}</span></span>
      </div>
      <div class="table-scroll">
        <table class="subnet-table">
          <thead>
            <tr>
              <th>Time</th>
              <th>Source</th>
              <th>Destination</th>
              <th>Length</th>
              <th>Info</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td>{{ sentPacket.timestamp }}</td>
              <td>{{ endpoint(sentPacket.srcIp, sentPacket.srcPort) }}</td>
              <td>{{ endpoint(sentPacket.dstIp, sentPacket.dstPort) }}</td>
              <td>{{ sentPacket.length }}</td>
              <td>{{ sentPacket.info || '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <p v-if="waitingForReply" class="empty-state">Waiting for a reply…</p>
      <p v-else-if="timeoutMessage" class="inline-error">{{ timeoutMessage }}</p>

      <div v-if="replies.length" class="table-scroll">
        <table class="subnet-table">
          <thead>
            <tr>
              <th>Time</th>
              <th>Source</th>
              <th>Destination</th>
              <th>Protocol</th>
              <th>Length</th>
              <th>Info</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(pkt, i) in replies" :key="i">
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
    </div>
  </section>
</template>
