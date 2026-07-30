<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ChevronDown, ChevronUp, Download, Gauge, Plug, Plus, ScanSearch, Square, Trash2, Upload } from '@lucide/vue'
import {
  createAuditJob,
  streamAuditJob,
  testSSHConnection,
  listSSHProfiles,
  saveSSHProfile,
  deleteSSHProfile,
  createCalibrationJob,
  streamCalibrationJob,
  BulkPortAuditApiError,
} from '../services/bulkPortAuditApi'
import type {
  AuditDevice,
  BulkPortAuditResult,
  CalibrationSummary,
  PortMode,
  ScanOrigin,
  SSHAuthMode,
  SSHProfileSummary,
} from '../types/bulkPortAudit'

function emptyDevice(): AuditDevice {
  return { device_name: '', customer_name: '', dealer_name: '', ip_addresses: [''] }
}

const devices = ref<AuditDevice[]>([emptyDevice()])

function addDevice() {
  devices.value.push(emptyDevice())
}
function removeDevice(index: number) {
  devices.value.splice(index, 1)
}
function addIP(deviceIndex: number) {
  devices.value[deviceIndex].ip_addresses.push('')
}
function removeIP(deviceIndex: number, ipIndex: number) {
  devices.value[deviceIndex].ip_addresses.splice(ipIndex, 1)
}

const jsonImportText = ref('')
const jsonImportError = ref('')
function importFromJSON() {
  jsonImportError.value = ''
  try {
    const parsed = JSON.parse(jsonImportText.value)
    if (!Array.isArray(parsed?.devices)) throw new Error('missing devices array')
    devices.value = parsed.devices.map((d: Partial<AuditDevice>) => ({
      device_name: d.device_name ?? '',
      customer_name: d.customer_name ?? '',
      dealer_name: d.dealer_name ?? '',
      ip_addresses: Array.isArray(d.ip_addresses) && d.ip_addresses.length ? d.ip_addresses : [''],
    }))
  } catch {
    jsonImportError.value = 'Geçersiz JSON — devices dizisini içeren bir nesne bekleniyor.'
  }
}

const portMode = ref<PortMode>('common')
const customPorts = ref('')
const targetRateLimit = ref(5)
const showAdvanced = ref(false)
const dialTimeoutDomesticMs = ref<number | null>(null)
const dialTimeoutInternationalMs = ref<number | null>(null)
const maxConcurrentDials = ref<number | null>(null)
const portRetries = ref<number | null>(null)
const origin = ref<ScanOrigin>('local')
const needsSSHFields = computed(() => origin.value === 'ssh' || origin.value === 'hybrid')
const sshHost = ref('')
const sshPort = ref(22)
const sshUsername = ref('')
const sshAuthMode = ref<SSHAuthMode>('password')
const sshPassword = ref('')
const sshPrivateKey = ref('')

const sshProfiles = ref<SSHProfileSummary[]>([])
const selectedProfileId = ref('')
const newProfileName = ref('')
const testConnectionStatus = ref<'idle' | 'testing' | 'success' | 'error'>('idle')
const testConnectionMessage = ref('')
const saveProfileMessage = ref('')

async function loadSSHProfiles() {
  try {
    sshProfiles.value = await listSSHProfiles()
  } catch {
    // Non-fatal — the saved-connections dropdown just stays empty.
  }
}
onMounted(loadSSHProfiles)

function onSelectProfile() {
  const profile = sshProfiles.value.find((p) => p.id === selectedProfileId.value)
  if (!profile) return
  sshHost.value = profile.host
  sshPort.value = profile.port
  sshUsername.value = profile.username
  sshAuthMode.value = profile.authMode
  sshPassword.value = ''
  sshPrivateKey.value = ''
  testConnectionStatus.value = 'idle'
}

// Editing any raw field after picking a profile means the form no longer
// matches that saved profile — fall back to ad-hoc (unsaved) entry.
function clearSelectedProfile() {
  selectedProfileId.value = ''
}

async function testConnection() {
  testConnectionStatus.value = 'testing'
  testConnectionMessage.value = ''
  try {
    await testSSHConnection(
      selectedProfileId.value
        ? { origin: 'ssh', sshProfileId: selectedProfileId.value }
        : {
            origin: 'ssh',
            sshHost: sshHost.value.trim(),
            sshPort: sshPort.value,
            sshUsername: sshUsername.value.trim(),
            sshAuthMode: sshAuthMode.value,
            sshPassword: sshAuthMode.value === 'password' ? sshPassword.value : undefined,
            sshPrivateKey: sshAuthMode.value === 'key' ? sshPrivateKey.value : undefined,
          },
    )
    testConnectionStatus.value = 'success'
  } catch (err) {
    testConnectionStatus.value = 'error'
    testConnectionMessage.value = err instanceof BulkPortAuditApiError ? err.message : 'Bağlantı kurulamadı.'
  }
}

async function saveProfile() {
  saveProfileMessage.value = ''
  try {
    await saveSSHProfile({
      name: newProfileName.value.trim(),
      host: sshHost.value.trim(),
      port: sshPort.value,
      username: sshUsername.value.trim(),
      authMode: sshAuthMode.value,
      password: sshAuthMode.value === 'password' ? sshPassword.value : undefined,
      privateKey: sshAuthMode.value === 'key' ? sshPrivateKey.value : undefined,
    })
    newProfileName.value = ''
    await loadSSHProfiles()
  } catch (err) {
    saveProfileMessage.value = err instanceof BulkPortAuditApiError ? err.message : 'Kaydedilemedi.'
  }
}

async function removeProfile(id: string) {
  await deleteSSHProfile(id).catch(() => {})
  if (selectedProfileId.value === id) selectedProfileId.value = ''
  await loadSSHProfiles()
}

const running = ref(false)
const error = ref('')
const portsDone = ref(0)
const portsTotal = ref(0)
// Karma modda yerel/uzak sunucu ilerlemesi ayrı raporlanır — ikisi farklı
// hedef sayıları üzerinden "hedef başına ortalama" hesaplandığından tek
// bir sayıya toplamak yanıltıcı olur (bkz. backend'deki runHybridAudit).
const localPortsDone = ref(0)
const localPortsTotal = ref(0)
const remotePortsDone = ref(0)
const remotePortsTotal = ref(0)
const liveFound = ref<{ ip: string; port: number; deviceName: string; source?: 'local' | 'remote' }[]>([])
const result = ref<BulkPortAuditResult | null>(null)
const expandedGroups = ref<Set<string>>(new Set())

let stop: (() => void) | null = null

function buildCleanDevices(): AuditDevice[] {
  return devices.value
    .map((d) => ({
      device_name: d.device_name.trim(),
      customer_name: d.customer_name.trim(),
      dealer_name: d.dealer_name.trim(),
      ip_addresses: d.ip_addresses.map((ip) => ip.trim()).filter(Boolean),
    }))
    .filter((d) => d.ip_addresses.length > 0)
}

function buildRequest() {
  const cleanDevices = buildCleanDevices()

  return {
    devices: cleanDevices,
    portMode: portMode.value,
    customPorts: portMode.value === 'custom' ? customPorts.value.trim() : undefined,
    targetRateLimit: targetRateLimit.value || undefined,
    dialTimeoutDomesticMs: dialTimeoutDomesticMs.value || undefined,
    dialTimeoutInternationalMs: dialTimeoutInternationalMs.value || undefined,
    maxConcurrentDials: maxConcurrentDials.value || undefined,
    portRetries: portRetries.value ?? undefined,
    origin: origin.value,
    sshProfileId: needsSSHFields.value && selectedProfileId.value ? selectedProfileId.value : undefined,
    sshHost: needsSSHFields.value && !selectedProfileId.value ? sshHost.value.trim() : undefined,
    sshPort: needsSSHFields.value && !selectedProfileId.value ? sshPort.value : undefined,
    sshUsername: needsSSHFields.value && !selectedProfileId.value ? sshUsername.value.trim() : undefined,
    sshAuthMode: needsSSHFields.value && !selectedProfileId.value ? sshAuthMode.value : undefined,
    sshPassword: needsSSHFields.value && !selectedProfileId.value && sshAuthMode.value === 'password' ? sshPassword.value : undefined,
    sshPrivateKey: needsSSHFields.value && !selectedProfileId.value && sshAuthMode.value === 'key' ? sshPrivateKey.value : undefined,
  }
}

const calibrating = ref(false)
const calibrationProgressText = ref('')
const calibrationSummary = ref<CalibrationSummary | null>(null)
const calibrationError = ref('')
const calibrationSteps = ref<{ ip: string; phase: 'rtt' | 'ramp' | 'refine'; step: number; rate: number; degraded: boolean }[]>([])
const showRampSteps = ref(false)
let stopCalibration: (() => void) | null = null

function phaseLabel(phase: 'rtt' | 'ramp' | 'refine'): string {
  return phase === 'rtt' ? 'RTT ölçümü' : phase === 'ramp' ? 'hız rampası' : 'ince arama'
}

function sourceLabel(source: 'local' | 'remote' | undefined): string {
  return source === 'remote' ? 'Uzak Sunucu' : 'Yerel'
}

async function runCalibration() {
  const cleanDevices = buildCleanDevices()
  if (!cleanDevices.length) return

  calibrating.value = true
  calibrationError.value = ''
  calibrationSummary.value = null
  calibrationSteps.value = []
  calibrationProgressText.value = 'Başlatılıyor...'

  try {
    // Aynı istek şekli (origin + SSH alanları dahil) gerçek taramayla
    // paylaşılır — yurt dışı hedefler artık gerçek taramanın kullanacağı
    // aynı yoldan (yerel ya da SSH sunucusu üzerinden) ölçülür.
    const { jobId } = await createCalibrationJob(buildRequest())
    stopCalibration = streamCalibrationJob(jobId, {
      onTargetProgress: (targetIndex, targetCount, ip, phase, step, rate, degraded) => {
        calibrationProgressText.value = `Hedef ${targetIndex + 1}/${targetCount} (${ip}) — ${phaseLabel(phase)}, adım ${step}`
        // Sadece hız rampası/ince arama adımları burada anlamlı — RTT
        // fazının test ettiği bir "hız" yok, o yüzden listeye eklenmiyor.
        if (phase === 'ramp' || phase === 'refine') {
          calibrationSteps.value.push({ ip, phase, step, rate, degraded })
        }
      },
      onDone: (summary) => {
        calibrationSummary.value = summary
        calibrating.value = false
        calibrationProgressText.value = ''
      },
      onStopped: () => {
        calibrating.value = false
        calibrationProgressText.value = ''
      },
      onError: (message) => {
        calibrationError.value = message
        calibrating.value = false
        calibrationProgressText.value = ''
      },
    })
  } catch (err) {
    calibrationError.value = err instanceof BulkPortAuditApiError ? err.message : 'Sınır tespiti başlatılamadı.'
    calibrating.value = false
  }
}

function cancelCalibration() {
  stopCalibration?.()
  stopCalibration = null
  calibrating.value = false
  calibrationProgressText.value = ''
}

// Fills the Gelişmiş Ayarlar fields with the calibration's recommendation —
// nothing is locked, the user can still edit any of these afterwards.
function applyCalibrationToSettings() {
  if (!calibrationSummary.value) return
  dialTimeoutDomesticMs.value = calibrationSummary.value.recommendedDialTimeoutDomesticMs
  dialTimeoutInternationalMs.value = calibrationSummary.value.recommendedDialTimeoutInternationalMs
  targetRateLimit.value = Math.round(calibrationSummary.value.recommendedTargetRateLimit * 10) / 10
  showAdvanced.value = true
}

const hasAnyIP = computed(() => devices.value.some((d) => d.ip_addresses.some((ip) => ip.trim())))

// WELL_KNOWN_PORT_COUNT mirrors the backend's own curated list length —
// only used to give the user a rough time estimate before starting, never
// sent to the server (the server computes the real count itself).
const WELL_KNOWN_PORT_COUNT = 240

function estimateCustomPortCount(spec: string): number {
  let count = 0
  for (const token of spec.split(',')) {
    const trimmed = token.trim()
    if (!trimmed) continue
    const [start, end] = trimmed.split('-').map((n) => parseInt(n.trim(), 10))
    if (!isNaN(start) && !isNaN(end)) {
      count += Math.max(0, end - start + 1)
    } else if (!isNaN(start)) {
      count += 1
    }
  }
  return count
}

const estimatedPortCount = computed(() => {
  if (portMode.value === 'full') return 65535
  if (portMode.value === 'custom') return estimateCustomPortCount(customPorts.value) || 0
  return WELL_KNOWN_PORT_COUNT
})

// Every target is paced independently and runs concurrently, so the wall-
// clock estimate only depends on ports-per-target ÷ rate — not on how
// many targets there are.
const estimatedDuration = computed(() => {
  const rate = targetRateLimit.value || 5
  const seconds = Math.ceil(estimatedPortCount.value / rate)
  if (seconds < 60) return `~${seconds} sn`
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `~${minutes} dk`
  return `~${(minutes / 60).toFixed(1)} saat`
})

function formatSeconds(totalSeconds: number): string {
  const seconds = Math.max(0, Math.round(totalSeconds))
  if (seconds < 60) return `${seconds} sn`
  const minutes = Math.floor(seconds / 60)
  const secs = seconds % 60
  if (minutes < 60) return `${minutes} dk ${secs} sn`
  const hours = Math.floor(minutes / 60)
  return `${hours} sa ${minutes % 60} dk`
}

// Geçen süre ve kalan süre tahmini, taramanın başındaki tek seferlik
// (statik) tahminden farklı olarak sürekli güncellenir — her saniye ve her
// yeni ilerleme bilgisiyle, o ana kadar GERÇEKTE gözlenen hıza (portsDone ÷
// geçen süre) göre yeniden hesaplanır. Bu yüzden hedefin filtreli port
// oranı, gecikme, tekrar deneme gibi başta bilinmeyen etkenlere göre
// zamanla artabilir ya da azalabilir — başta hesaplanan değere sabit kalmaz.
const scanStartedAt = ref<number | null>(null)
const nowTick = ref(Date.now())
let tickTimer: ReturnType<typeof setInterval> | null = null

function startTicker() {
  scanStartedAt.value = Date.now()
  nowTick.value = Date.now()
  stopTicker()
  tickTimer = setInterval(() => {
    nowTick.value = Date.now()
  }, 1000)
}

function stopTicker() {
  if (tickTimer) {
    clearInterval(tickTimer)
    tickTimer = null
  }
}
onUnmounted(stopTicker)

const elapsedSeconds = computed(() => {
  if (!scanStartedAt.value) return 0
  return (nowTick.value - scanStartedAt.value) / 1000
})

function estimateRemainingSeconds(done: number, total: number): number | null {
  if (!running.value || done <= 0 || total <= 0 || elapsedSeconds.value <= 0) return null
  const observedRate = done / elapsedSeconds.value // gerçekte gözlenen port/sn
  const remainingPorts = total - done
  if (remainingPorts <= 0) return 0
  if (observedRate <= 0) return null
  return remainingPorts / observedRate
}

const dynamicRemainingSeconds = computed<number | null>(() => estimateRemainingSeconds(portsDone.value, portsTotal.value))

// Karma modda yerel ve uzak sunucu birbirinden bağımsız hızlarda ilerler;
// işin tamamı ikisi de bitince biter, o yüzden toplam kalan süre ikisinin
// kendi tahmini arasındaki DAHA BÜYÜK olanı — daha yavaş olan taraf işi
// bitirene kadar iş bitmiş sayılmaz.
const hybridRemainingSeconds = computed<number | null>(() => {
  const localRemaining = localPortsTotal.value > 0 ? estimateRemainingSeconds(localPortsDone.value, localPortsTotal.value) : null
  const remoteRemaining = remotePortsTotal.value > 0 ? estimateRemainingSeconds(remotePortsDone.value, remotePortsTotal.value) : null
  if (localRemaining === null && remoteRemaining === null) return null
  return Math.max(localRemaining ?? 0, remoteRemaining ?? 0)
})

async function start() {
  if (running.value || !hasAnyIP.value) return
  error.value = ''
  portsDone.value = 0
  portsTotal.value = 0
  localPortsDone.value = 0
  localPortsTotal.value = 0
  remotePortsDone.value = 0
  remotePortsTotal.value = 0
  liveFound.value = []
  result.value = null
  running.value = true
  startTicker()
  try {
    const { jobId } = await createAuditJob(buildRequest())
    stop = streamAuditJob(jobId, {
      onStarted: (total) => {
        if (!total) return
        portsTotal.value = total
        // The per-half progress ticks (source: 'local'/'remote') only start
        // arriving once each half has actually scanned PROGRESS_EVERY ports
        // — until then the denominator would sit at 0, which reads as "not
        // tracking anything" even though the job total is already known.
        localPortsTotal.value = total
        remotePortsTotal.value = total
      },
      onProgress: (done, total, source) => {
        if (source === 'local') {
          localPortsDone.value = done
          localPortsTotal.value = total
        } else if (source === 'remote') {
          remotePortsDone.value = done
          remotePortsTotal.value = total
        } else {
          portsDone.value = done
          portsTotal.value = total
        }
      },
      onPortOpen: (ip, port, deviceName, source) => {
        liveFound.value.unshift({ ip, port, deviceName, source })
      },
      onDone: (auditResult) => {
        result.value = auditResult
        running.value = false
        stopTicker()
      },
      onStopped: () => {
        running.value = false
        stopTicker()
      },
      onError: (message) => {
        error.value = message
        running.value = false
        stopTicker()
      },
    })
  } catch (err) {
    error.value = err instanceof BulkPortAuditApiError ? err.message : 'Tarama başlatılamadı.'
    running.value = false
    stopTicker()
  }
}

function cancelScan() {
  stop?.()
  stop = null
  running.value = false
  stopTicker()
}

// Bayi → Müşteri → Cihaz hiyerarşisinde grupla; sadece açık portu olan
// hedefler rapora dahil edilir (kapalı/filtreli olanlar zaten gösterilmiyor).
const groupedReport = computed(() => {
  if (!result.value) return []
  const dealers = new Map<string, Map<string, typeof result.value.targets>>()
  for (const target of result.value.targets) {
    if (!target.openPorts.length) continue
    if (!dealers.has(target.dealerName)) dealers.set(target.dealerName, new Map())
    const customers = dealers.get(target.dealerName)!
    if (!customers.has(target.customerName)) customers.set(target.customerName, [])
    customers.get(target.customerName)!.push(target)
  }
  return Array.from(dealers.entries()).map(([dealerName, customers]) => ({
    dealerName,
    customers: Array.from(customers.entries()).map(([customerName, targets]) => ({ customerName, targets })),
  }))
})

function toggleGroup(key: string) {
  if (expandedGroups.value.has(key)) expandedGroups.value.delete(key)
  else expandedGroups.value.add(key)
}

function exportCSV() {
  if (!result.value) return
  const rows = [['Bayi', 'Müşteri', 'Cihaz', 'IP', 'Konum', 'Açık Portlar']]
  for (const target of result.value.targets) {
    if (!target.openPorts.length) continue
    rows.push([target.dealerName, target.customerName, target.deviceName, target.ip, target.isDomestic ? 'Yurt İçi' : 'Yurt Dışı', target.openPorts.join(';')])
  }
  const csv = rows.map((row) => row.map((cell) => `"${cell.replace(/"/g, '""')}"`).join(',')).join('\r\n')
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `port-denetim-raporu-${new Date().toISOString().slice(0, 10)}.csv`
  link.click()
  URL.revokeObjectURL(url)
}
</script>

<template>
  <section class="panel bulk-port-audit">
    <div class="panel-title">
      <ScanSearch :size="18" />
      <h2>Toplu Port Denetimi</h2>
    </div>

    <section class="audit-devices">
      <h3 class="whois-section-title">Cihazlar</h3>
      <div v-for="(device, dIndex) in devices" :key="dIndex" class="audit-device-card">
        <div class="field-row">
          <label class="field compact">
            <span>Cihaz Adı</span>
            <input v-model="device.device_name" autocomplete="off" placeholder="A Server" />
          </label>
          <label class="field compact">
            <span>Müşteri</span>
            <input v-model="device.customer_name" autocomplete="off" placeholder="Müşteri 1" />
          </label>
          <label class="field compact">
            <span>Bayi</span>
            <input v-model="device.dealer_name" autocomplete="off" placeholder="Bayi 1" />
          </label>
          <button type="button" class="icon-button audit-remove-device" :disabled="devices.length === 1" @click="removeDevice(dIndex)">
            <Trash2 :size="14" />
          </button>
        </div>

        <div v-for="(_, ipIndex) in device.ip_addresses" :key="ipIndex" class="field-with-action audit-ip-row">
          <input v-model="device.ip_addresses[ipIndex]" autocomplete="off" placeholder="88.225.227.23" />
          <button type="button" class="icon-button" :disabled="device.ip_addresses.length === 1" @click="removeIP(dIndex, ipIndex)">
            <Trash2 :size="14" />
          </button>
        </div>
        <button type="button" class="text-button" @click="addIP(dIndex)">
          <Plus :size="14" />
          <span>IP Ekle</span>
        </button>
      </div>

      <button type="button" class="secondary-button" @click="addDevice">
        <Plus :size="16" />
        <span>Cihaz Ekle</span>
      </button>
    </section>

    <details class="audit-collapsible audit-json-import">
      <summary>JSON'dan İçe Aktar (opsiyonel)</summary>
      <textarea v-model="jsonImportText" rows="4" placeholder='{"devices": [{"device_name": "...", "customer_name": "...", "dealer_name": "...", "ip_addresses": ["..."]}]}'></textarea>
      <button type="button" class="secondary-button" @click="importFromJSON">
        <Upload :size="14" />
        <span>İçe Aktar (üzerine yazar)</span>
      </button>
      <p v-if="jsonImportError" class="inline-error">{{ jsonImportError }}</p>
    </details>

    <details class="audit-collapsible audit-calibration">
      <summary>Sınırları Tespit Et (opsiyonel)</summary>
      <p class="mail-receiver-status-note">
        Taramadan önce her hedefe gerçek ölçüm denemeleri yapılır — gerçek gecikmeye (RTT) göre güvenli bir port yanıt bekleme süresi, ve hedef kademeli olarak zorlanarak güvenli bir azami hız önerilir. <strong>Bu, normal taramadan daha görünür/agresif bir test trafiğidir</strong> ve hedef başına birkaç on saniye sürebilir.
        <template v-if="origin === 'ssh' || origin === 'hybrid'">
          Yurt dışı hedefler, gerçek tarama hangi yoldan geçecekse (yukarıdaki SSH sunucusu üzerinden) o yoldan ölçülür — bu sayede önerilen hız, yerelden değil gerçek bağlantı noktasından gözlenen gecikmeye göre belirlenir.
        </template>
      </p>
      <div class="field-row">
        <button type="button" class="secondary-button" :disabled="!hasAnyIP || calibrating" @click="runCalibration">
          <Gauge :size="14" />
          <span>{{ calibrating ? 'Ölçülüyor...' : 'Sınırları Tespit Et' }}</span>
        </button>
        <button v-if="calibrating" type="button" class="secondary-button" @click="cancelCalibration">
          <Square :size="14" />
          <span>İptal</span>
        </button>
      </div>
      <p v-if="calibrationProgressText" class="mail-receiver-status-note">{{ calibrationProgressText }}</p>
      <p v-if="calibrationError" class="inline-error">{{ calibrationError }}</p>

      <section v-if="calibrationSteps.length" class="audit-calibration-steps">
        <button type="button" class="secondary-button" @click="showRampSteps = !showRampSteps">
          <ChevronUp v-if="showRampSteps" :size="14" />
          <ChevronDown v-else :size="14" />
          <span>{{ showRampSteps ? 'Hız Rampasını Gizle' : 'Hız Rampasını Göster (Canlı)' }}</span>
        </button>
        <template v-if="showRampSteps">
          <h4 class="whois-section-title">Hız Rampası — Canlı</h4>
          <ul class="receiver-conversation">
            <li v-for="(s, i) in calibrationSteps.slice(-30).reverse()" :key="i" class="receiver-bubble">
              <strong>{{ s.ip }}</strong> — {{ phaseLabel(s.phase) }}, adım {{ s.step }}: {{ s.rate.toFixed(1) }} port/sn
              <span :class="s.degraded ? 'inline-error' : ''">{{ s.degraded ? ' → bozuldu' : ' → iyi' }}</span>
            </li>
          </ul>
        </template>
      </section>

      <div v-if="calibrationSummary" class="audit-calibration-result">
        <table class="audit-report-table">
          <thead>
            <tr><th>IP</th><th>Konum</th><th>Önerilen Timeout (ms)</th><th>Önerilen Hız (port/sn)</th></tr>
          </thead>
          <tbody>
            <tr v-for="t in calibrationSummary.targets" :key="t.ip">
              <td class="dns-mono">{{ t.ip }}</td>
              <td>{{ t.isDomestic ? 'Yurt İçi' : 'Yurt Dışı' }}</td>
              <td class="dns-mono">{{ t.recommendedDialTimeoutMs }}{{ !t.timeoutCalibrated ? ' (varsayılan — hiç yanıt alınamadı)' : '' }}</td>
              <td class="dns-mono">{{ t.recommendedRatePerSecond.toFixed(1) }}</td>
            </tr>
          </tbody>
        </table>
        <p class="mail-receiver-status-note">
          Önerilen ayarlar: Yurt İçi timeout {{ calibrationSummary.recommendedDialTimeoutDomesticMs }}ms, Yurt Dışı timeout {{ calibrationSummary.recommendedDialTimeoutInternationalMs }}ms, hedef başına hız {{ calibrationSummary.recommendedTargetRateLimit.toFixed(1) }} port/sn (en toleranssız hedefe göre).
        </p>
        <button type="button" class="secondary-button" @click="applyCalibrationToSettings">
          <span>Ayarlara Uygula</span>
        </button>
      </div>
    </details>

    <form class="mail-form" @submit.prevent="running ? cancelScan() : start()">
      <div class="field-row">
        <label class="field">
          <span>Kapsam</span>
          <select v-model="portMode" :disabled="running">
            <option value="common">Bilinen Portlar (~240 port, hızlı)</option>
            <option value="full">Tüm Portlar (1-65535)</option>
            <option value="custom">Özel (liste/aralık)</option>
          </select>
        </label>
        <label class="field">
          <span>Hedef Başına Hız (port/saniye)</span>
          <input v-model.number="targetRateLimit" type="number" min="0.1" step="0.5" :disabled="running" />
        </label>
      </div>
      <p class="mail-receiver-status-note">
        Her hedef IP kendi hızında, birbirinden bağımsız ve aynı anda taranır — düşük bir hız (ör. 2-5) her hedefin görünürdeki tarama izini düşük tutar, hedef sayısı arttıkça toplam hız da artar. Tahmini süre: <strong>{{ estimatedDuration }}</strong> ({{ estimatedPortCount }} port/hedef).
      </p>
      <label v-if="portMode === 'custom'" class="field">
        <span>Portlar</span>
        <input v-model="customPorts" autocomplete="off" placeholder="22,80,443,1000-2000" :disabled="running" />
        <span class="receiver-address-meta">Virgülle ayrılmış port listesi ve/veya aralık ("başlangıç-bitiş") — ikisi birlikte de yazılabilir.</span>
      </label>
      <p v-if="portMode === 'full'" class="mail-receiver-status-note">
        Tüm portlar seçildi — güvenli (düşük) bir hızla bu gerçekten saatler sürer, bu port taraması tespit sistemlerinden kaçınmanın doğal bedelidir. Hızlı ama daha görünür bir tarama istiyorsan hızı artırabilirsin.
      </p>

      <div class="field-row">
        <label class="field">
          <span>Tarama Kaynağı</span>
          <select v-model="origin" :disabled="running">
            <option value="local">Yerel (bu bilgisayardan)</option>
            <option value="ssh">Uzak Sunucu (SSH)</option>
            <option value="hybrid">Karma (Yurt İçi Yerel + Yurt Dışı Uzak Sunucu)</option>
          </select>
        </label>
      </div>
      <p v-if="origin === 'hybrid'" class="mail-receiver-status-note">
        Yurt içi (Türkiye) olarak tespit edilen hedefler bu bilgisayardan, yurt dışı hedefler ise aşağıdaki SSH sunucusundan — ikisi aynı anda, birbirinden bağımsız hızlarında taranır.
      </p>

      <template v-if="origin === 'ssh' || origin === 'hybrid'">
        <div class="field-row">
          <label class="field">
            <span>Kayıtlı Bağlantılar</span>
            <select v-model="selectedProfileId" @change="onSelectProfile" :disabled="running">
              <option value="">— Yeni / kayıtsız bağlantı —</option>
              <option v-for="p in sshProfiles" :key="p.id" :value="p.id">{{ p.name }} ({{ p.host }})</option>
            </select>
          </label>
          <button
            v-if="selectedProfileId"
            type="button"
            class="icon-button"
            title="Kayıtlı bağlantıyı sil"
            :disabled="running"
            @click="removeProfile(selectedProfileId)"
          >
            <Trash2 :size="14" />
          </button>
        </div>
        <div class="field-row">
          <label class="field">
            <span>SSH Host</span>
            <input v-model="sshHost" autocomplete="off" placeholder="1.2.3.4" :disabled="running" @input="clearSelectedProfile" />
          </label>
          <label class="field">
            <span>SSH Port</span>
            <input v-model.number="sshPort" type="number" min="1" max="65535" :disabled="running" @input="clearSelectedProfile" />
          </label>
        </div>
        <div class="field-row">
          <label class="field">
            <span>Kullanıcı Adı</span>
            <input v-model="sshUsername" autocomplete="off" :disabled="running" @input="clearSelectedProfile" />
          </label>
          <label class="field">
            <span>Kimlik Doğrulama</span>
            <select v-model="sshAuthMode" :disabled="running" @change="clearSelectedProfile">
              <option value="password">Parola</option>
              <option value="key">Özel Anahtar</option>
            </select>
          </label>
        </div>
        <label v-if="sshAuthMode === 'password'" class="field">
          <span>Parola</span>
          <input v-model="sshPassword" type="password" autocomplete="off" :disabled="running" @input="clearSelectedProfile" :placeholder="selectedProfileId ? '(kayıtlı — değiştirmek için yeniden gir)' : ''" />
        </label>
        <label v-else class="field">
          <span>Özel Anahtar (PEM)</span>
          <textarea v-model="sshPrivateKey" rows="4" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" :disabled="running" @input="clearSelectedProfile"></textarea>
        </label>

        <div class="field-row">
          <button type="button" class="secondary-button" :disabled="testConnectionStatus === 'testing'" @click="testConnection">
            <Plug :size="14" />
            <span>{{ testConnectionStatus === 'testing' ? 'Bağlanılıyor...' : 'Bağlantıyı Kur' }}</span>
          </button>
        </div>
        <p v-if="testConnectionStatus === 'success'" class="mail-receiver-status-note">✓ Bağlantı başarılı.</p>
        <p v-if="testConnectionStatus === 'error'" class="inline-error">✗ {{ testConnectionMessage }}</p>

        <div v-if="!selectedProfileId" class="field-row">
          <label class="field">
            <span>Bu Bağlantıyı Kaydet (opsiyonel)</span>
            <input v-model="newProfileName" autocomplete="off" placeholder="Profil adı, ör. Almanya Sunucusu" :disabled="running" />
          </label>
          <button type="button" class="secondary-button" :disabled="running || !newProfileName.trim()" @click="saveProfile">
            <span>Kaydet</span>
          </button>
        </div>
        <p v-if="saveProfileMessage" class="inline-error">{{ saveProfileMessage }}</p>
      </template>

      <section class="audit-advanced">
        <button type="button" class="text-button" @click="showAdvanced = !showAdvanced">
          <ChevronUp v-if="showAdvanced" :size="14" />
          <ChevronDown v-else :size="14" />
          <span>Gelişmiş Ayarlar</span>
        </button>
        <div v-if="showAdvanced" class="field-row">
          <label class="field">
            <span>Port Yanıt Bekleme Süresi — Yurt İçi (ms)</span>
            <input v-model.number="dialTimeoutDomesticMs" type="number" min="100" max="5000" step="50" placeholder="300 (varsayılan)" :disabled="running" />
            <span class="receiver-address-meta">Hedefin Türkiye IP'si olup olmadığı otomatik tespit edilir. Yurt içi hedeflerde RTT düşük olduğundan kısa bir süre yeterlidir — daha düşük burst/daha hızlı tarama sağlar.</span>
          </label>
          <label class="field">
            <span>Port Yanıt Bekleme Süresi — Yurt Dışı (ms)</span>
            <input v-model.number="dialTimeoutInternationalMs" type="number" min="100" max="5000" step="50" placeholder="800 (varsayılan)" :disabled="running" />
            <span class="receiver-address-meta">Yurt dışı hedeflerde RTT daha yüksek olabileceğinden daha uzun bir süre gerekir — çok kısaltırsan gerçekten açık portlar yanlışlıkla "kapalı" görünebilir.</span>
          </label>
        </div>
        <div v-if="showAdvanced" class="field-row">
          <label class="field">
            <span>Toplam Eşzamanlı İstek (tüm hedefler)</span>
            <input v-model.number="maxConcurrentDials" type="number" min="10" max="2000" step="10" placeholder="boş = otomatik (hedef sayısı × hıza göre)" :disabled="running" />
            <span class="receiver-address-meta">Boş bırakılırsa, zaten ayarladığın hız/hedef sayısına göre otomatik hesaplanır — ekstra bir yavaşlatma eklemez. Sadece kendi bilgisayarını/SSH sunucunu korumak için elle daha düşük bir tavan koymak istersen bu alanı doldur.</span>
          </label>
          <label class="field">
            <span>Filtreli Portlar İçin Tekrar Deneme</span>
            <input v-model.number="portRetries" type="number" min="0" max="5" step="1" placeholder="0 (varsayılan)" :disabled="running" />
            <span class="receiver-address-meta">Sadece yanıtsız/belirsiz (filtreli) portlar tekrar denenir — kesin açık/kapalı sonuçlar etkilenmez. Artırmak güvenilirliği artırır ama filtreli portlarda süreyi de uzatır.</span>
          </label>
        </div>
      </section>

      <button v-if="!running" class="primary-button" type="submit" :disabled="!hasAnyIP">
        <ScanSearch :size="16" />
        <span>Taramayı Başlat</span>
      </button>
      <button v-else class="secondary-button" type="submit">
        <Square :size="16" />
        <span>İptal</span>
      </button>
    </form>

    <p v-if="error" class="inline-error">{{ error }}</p>

    <div v-if="origin === 'hybrid' && (running || localPortsTotal || remotePortsTotal)" class="ids-stats-row">
      <div class="stat-tile">
        <div class="stat-num">{{ localPortsDone }} / {{ localPortsTotal }}</div>
        <div class="stat-label">Yerel (Yurt İçi)</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ remotePortsDone }} / {{ remotePortsTotal }}</div>
        <div class="stat-label">Uzak Sunucu (Yurt Dışı)</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ liveFound.length }}</div>
        <div class="stat-label">Bulunan Açık Port</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ formatSeconds(elapsedSeconds) }}</div>
        <div class="stat-label">Geçen Süre</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ hybridRemainingSeconds !== null ? '~' + formatSeconds(hybridRemainingSeconds) : '—' }}</div>
        <div class="stat-label">Kalan Süre (tahmini)</div>
      </div>
    </div>

    <div v-else-if="running || portsTotal" class="ids-stats-row">
      <div class="stat-tile">
        <div class="stat-num">{{ portsDone }} / {{ portsTotal }}</div>
        <div class="stat-label">Taranan Port</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ liveFound.length }}</div>
        <div class="stat-label">Bulunan Açık Port</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ formatSeconds(elapsedSeconds) }}</div>
        <div class="stat-label">Geçen Süre</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ dynamicRemainingSeconds !== null ? '~' + formatSeconds(dynamicRemainingSeconds) : '—' }}</div>
        <div class="stat-label">Kalan Süre (tahmini)</div>
      </div>
    </div>

    <section v-if="liveFound.length" class="mail-receiver-mails">
      <h3 class="whois-section-title">Canlı Bulunanlar</h3>
      <ul class="receiver-conversation">
        <li v-for="(f, i) in liveFound.slice(0, 50)" :key="i" class="receiver-bubble">
          <strong>{{ f.deviceName || f.ip }}</strong> — {{ f.ip }}:{{ f.port }}
          <span v-if="origin === 'hybrid'" class="audit-source-badge" :class="f.source">{{ sourceLabel(f.source) }}</span>
        </li>
      </ul>
    </section>

    <section v-if="result" class="audit-report">
      <div class="receiver-mails-head">
        <h3 class="whois-section-title">Rapor</h3>
        <button type="button" class="secondary-button" @click="exportCSV">
          <Download :size="14" />
          <span>CSV Olarak Dışa Aktar</span>
        </button>
      </div>
      <p v-if="!groupedReport.length" class="dns-empty">Açık port bulunamadı.</p>
      <div v-for="dealer in groupedReport" :key="dealer.dealerName" class="audit-report-dealer">
        <h4>{{ dealer.dealerName || '(Bayi belirtilmemiş)' }}</h4>
        <div v-for="customer in dealer.customers" :key="customer.customerName" class="audit-report-customer">
          <div class="receiver-mail-head" @click="toggleGroup(dealer.dealerName + '|' + customer.customerName)">
            <strong>{{ customer.customerName || '(Müşteri belirtilmemiş)' }}</strong>
            <ChevronUp v-if="expandedGroups.has(dealer.dealerName + '|' + customer.customerName)" :size="16" />
            <ChevronDown v-else :size="16" />
          </div>
          <table v-if="expandedGroups.has(dealer.dealerName + '|' + customer.customerName)" class="audit-report-table">
            <thead>
              <tr>
                <th>Cihaz</th><th>IP</th><th>Konum</th>
                <th v-if="origin === 'hybrid'">Kaynak</th>
                <th>Açık Portlar</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="target in customer.targets" :key="target.ip">
                <td>{{ target.deviceName }}</td>
                <td class="dns-mono">{{ target.ip }}</td>
                <td>{{ target.isDomestic ? 'Yurt İçi' : 'Yurt Dışı' }}</td>
                <td v-if="origin === 'hybrid'">
                  <span class="audit-source-badge" :class="target.isDomestic ? 'local' : 'remote'">{{ target.isDomestic ? 'Yerel' : 'Uzak Sunucu' }}</span>
                </td>
                <td class="dns-mono">{{ target.openPorts.join(', ') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>
  </section>
</template>
