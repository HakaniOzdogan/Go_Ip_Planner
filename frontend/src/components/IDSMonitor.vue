<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { Play, ShieldAlert, Square } from '@lucide/vue'
import { listInterfaces } from '../services/packetCaptureApi'
import { streamIDS } from '../services/idsApi'
import type { NetworkInterfaceInfo } from '../types/packetCapture'
import type { IDSAlert, IDSStats } from '../types/ids'

const interfaces = ref<NetworkInterfaceInfo[]>([])
const selectedInterface = ref('')
const monitoring = ref(false)
const error = ref('')
const statusMessage = ref('')

const stats = ref<IDSStats>({ packetsAnalyzed: 0, alertsRaised: 0 })
const alerts = ref<IDSAlert[]>([])

let stop: (() => void) | null = null

onMounted(async () => {
  try {
    interfaces.value = await listInterfaces()
    const withAddress = interfaces.value.find((i) => i.addresses?.length)
    selectedInterface.value = (withAddress ?? interfaces.value[0])?.name ?? ''
  } catch {
    error.value = 'Ağ arayüzleri yüklenemedi.'
  }
})

function start() {
  if (monitoring.value || !selectedInterface.value) return
  error.value = ''
  statusMessage.value = ''
  stats.value = { packetsAnalyzed: 0, alertsRaised: 0 }
  stop = streamIDS(selectedInterface.value, {
    onStarted: () => {
      monitoring.value = true
    },
    onAlert: (alert) => {
      alerts.value.unshift(alert)
    },
    onStats: (s) => {
      stats.value = s
    },
    onStopped: (message) => {
      monitoring.value = false
      statusMessage.value = message || 'İzleme durduruldu.'
    },
    onError: (message) => {
      monitoring.value = false
      error.value = message
    },
  })
}

function stopMonitoring() {
  stop?.()
  stop = null
  monitoring.value = false
  statusMessage.value = 'İzleme durduruldu.'
}

const categoryLabels: Record<string, string> = {
  port_scan: 'Port Taraması',
  syn_flood: 'SYN Flood',
  icmp_flood: 'ICMP Flood (Ping Flood)',
  arp_spoof: 'ARP Spoofing Şüphesi',
  malicious_payload: 'Zararlı Payload İçeriği',
  correlated_attack: 'Korelasyonlu Saldırı',
}

onUnmounted(() => stop?.())
</script>

<template>
  <section class="panel ids-monitor">
    <div class="panel-title">
      <ShieldAlert :size="18" />
      <h2>IDS Monitor</h2>
    </div>

    <form class="mail-form" @submit.prevent="monitoring ? stopMonitoring() : start()">
      <label class="field">
        <span>Ağ Arayüzü</span>
        <select v-model="selectedInterface" :disabled="monitoring">
          <option v-for="iface in interfaces" :key="iface.name" :value="iface.name">
            {{ iface.description || iface.name }}
          </option>
        </select>
      </label>
      <button v-if="!monitoring" class="primary-button" type="submit" :disabled="!selectedInterface">
        <Play :size="16" />
        <span>İzlemeye Başla</span>
      </button>
      <button v-else class="secondary-button" type="submit">
        <Square :size="16" />
        <span>Durdur</span>
      </button>
    </form>

    <p v-if="error" class="inline-error">{{ error }}</p>
    <p v-if="statusMessage && !error" class="mail-receiver-status-note">{{ statusMessage }}</p>

    <div class="ids-stats-row">
      <div class="stat-tile">
        <div class="stat-num">{{ stats.packetsAnalyzed }}</div>
        <div class="stat-label">Analiz Edilen Paket</div>
      </div>
      <div class="stat-tile" :class="{ alert: stats.alertsRaised > 0 }">
        <div class="stat-num">{{ stats.alertsRaised }}</div>
        <div class="stat-label">Üretilen Alarm</div>
      </div>
    </div>

    <section class="ids-alerts">
      <h3 class="whois-section-title">Alarmlar ({{ alerts.length }})</h3>
      <p v-if="!alerts.length" class="dns-empty">Henüz bir alarm üretilmedi.</p>
      <div v-for="alert in alerts" :key="alert.id" class="ids-alert-card" :class="alert.severity">
        <div class="ids-alert-head">
          <span class="ids-severity-badge" :class="alert.severity">{{ alert.severity }}</span>
          <strong>{{ categoryLabels[alert.category] || alert.category }}</strong>
          <span class="receiver-bubble-time">{{ alert.timestamp }}</span>
        </div>
        <p class="ids-alert-detail">{{ alert.detail }}</p>
      </div>
    </section>
  </section>
</template>
