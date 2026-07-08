<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Send } from '@lucide/vue'
import { listInterfaces } from '../services/packetCaptureApi'
import { streamSend } from '../services/packetSenderApi'
import type { NetworkInterfaceInfo, PacketInfo } from '../types/packetCapture'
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

onUnmounted(() => stopStream?.())
</script>

<template>
  <section class="panel packet-sender">
    <div class="panel-title">
      <Send :size="18" />
      <h2>Packet Sender</h2>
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

      <label class="field">
        <span>Destination IP</span>
        <input v-model="dstIp" autocomplete="off" placeholder="192.168.1.1" :disabled="sending" />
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
