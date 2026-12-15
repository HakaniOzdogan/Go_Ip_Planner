<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ChevronDown, ChevronUp, Download, FileSpreadsheet, FileText, Gauge, Plug, Plus, ScanSearch, Square, Trash2, Upload } from '@lucide/vue'
import jsPDF from 'jspdf'
import autoTable from 'jspdf-autotable'
import { Document, HeadingLevel, Packer, Paragraph, Table, TableCell, TableRow, TextRun, WidthType } from 'docx'
import {
  createAuditJob,
  streamAuditJob,
  connectSSH as apiConnectSSH,
  disconnectSSH as apiDisconnectSSH,
  getSSHConnectionStatus,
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
  // Elle IP eklerken listeyi kapalı bırakmak kafa karıştırır — yeni eklenen
  // alan görünür olsun.
  expandedIPLists.value.add(deviceIndex)
}
function removeIP(deviceIndex: number, ipIndex: number) {
  devices.value[deviceIndex].ip_addresses.splice(ipIndex, 1)
}

// Bir cihazın IP listesi çok uzun olabilir (özellikle JSON'dan içe
// aktarınca) — kısa listeler her zaman açık, uzun olanlar varsayılan kapalı
// başlar ve bir düğmeyle tek tek açılabilir, sayfa gereksiz yere
// uzamasın diye.
const IP_LIST_COLLAPSE_THRESHOLD = 3
const expandedIPLists = ref<Set<number>>(new Set())
function toggleIPList(deviceIndex: number) {
  if (expandedIPLists.value.has(deviceIndex)) expandedIPLists.value.delete(deviceIndex)
  else expandedIPLists.value.add(deviceIndex)
}
function visibleIPCount(deviceIndex: number, total: number): number {
  if (total <= IP_LIST_COLLAPSE_THRESHOLD || expandedIPLists.value.has(deviceIndex)) return total
  return IP_LIST_COLLAPSE_THRESHOLD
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
    // Yeni içe aktarılan cihaz indexleri eskisiyle örtüşmeyebilir — kalan
    // "açık" işaretleri yanlış cihaza uygulanmasın diye sıfırlanır.
    expandedIPLists.value.clear()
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

// Hız ön ayarları: sınırlar tespit edilmeden (kalibrasyon çalıştırılmadan)
// önce hep bu sabit değerlerdedir — "Optimum" backend'in kendi
// varsayılanlarını kullanır (null = 300ms/800ms). Sınırlar Tespit Et
// çalıştırılıp "Ayarlara Uygula" ile onaylanınca, üçü de kalibrasyonun
// bulduğu gerçek güvenli hıza göre YENİDEN hesaplanır (bkz.
// applyCalibrationToSettings) — Hızlı, kalibrasyonun bulduğu tam güvenli
// tavan; Optimum/Yavaş bunun oranlı, daha temkinli kesirleri. Böylece
// kalibrasyon sonrası da üç seçenek anlamlı kalır, tek bir sabit sayıya
// indirgenmez.
type RatePreset = 'slow' | 'optimum' | 'fast'
type RatePresetValue = { label: string; rate: number; domesticMs: number | null; intlMs: number | null }
const defaultRatePresets: Record<RatePreset, RatePresetValue> = {
  slow: { label: 'Yavaş', rate: 2, domesticMs: 500, intlMs: 1200 },
  optimum: { label: 'Optimum', rate: 5, domesticMs: null, intlMs: null },
  fast: { label: 'Hızlı', rate: 15, domesticMs: 150, intlMs: 500 },
}
const ratePresets = ref<Record<RatePreset, RatePresetValue>>({
  slow: { ...defaultRatePresets.slow },
  optimum: { ...defaultRatePresets.optimum },
  fast: { ...defaultRatePresets.fast },
})
const ratePresetOrder: RatePreset[] = ['slow', 'optimum', 'fast']

function roundRate(n: number): number {
  return Math.max(0.1, Math.round(n * 10) / 10)
}

function applyRatePreset(preset: RatePreset) {
  const p = ratePresets.value[preset]
  targetRateLimit.value = p.rate
  dialTimeoutDomesticMs.value = p.domesticMs
  dialTimeoutInternationalMs.value = p.intlMs
}

const activeRatePreset = computed<RatePreset | null>(() => {
  for (const key of ratePresetOrder) {
    const p = ratePresets.value[key]
    if (targetRateLimit.value === p.rate && dialTimeoutDomesticMs.value === p.domesticMs && dialTimeoutInternationalMs.value === p.intlMs) {
      return key
    }
  }
  return null
})
const maxConcurrentDials = ref<number | null>(null)
const portRetries = ref<number | null>(null)
const origin = ref<ScanOrigin>('local')
const needsSSHFields = computed(() => origin.value === 'ssh' || origin.value === 'hybrid' || origin.value === 'dual')
// "Karma" splits targets by domestic/international (each scanned once,
// from whichever side that classification sends it to); "Her İkisi" scans
// every target from BOTH sides at once for comparison, so the same split
// live tables use a different label here to avoid implying a domestic/
// international split that isn't actually happening in that mode.
// statLabels: used on the stat tiles (which have no separate source badge,
// so the source name needs to be in the text itself). qualifier: used next
// to the "Yerel"/"Uzak Sunucu" badge in the live-results tables, where
// repeating the source name would be redundant — just the extra context
// (which geography, or which mode) goes here.
const splitGroupLabels = computed(() =>
  origin.value === 'dual'
    ? {
        statLabels: { local: 'Yerel Tarama', remote: 'Uzak Sunucu Tarama' },
        qualifier: { local: '', remote: '' },
      }
    : {
        statLabels: { local: 'Yerel (Yurt İçi)', remote: 'Uzak Sunucu (Yurt Dışı)' },
        qualifier: { local: 'Yurt İçi', remote: 'Yurt Dışı' },
      },
)
const sshHost = ref('')
const sshPort = ref(22)
const sshUsername = ref('')
const sshAuthMode = ref<SSHAuthMode>('password')
const sshPassword = ref('')
const sshPrivateKey = ref('')

const sshProfiles = ref<SSHProfileSummary[]>([])
const selectedProfileId = ref('')
const newProfileName = ref('')
// testConnectionStatus/testConnectionMessage now track the PERSISTENT
// connection (see connectSSH/disconnectSSHConnection below) — "success"
// means a live SSH connection is currently held open on the backend and
// will be reused by scan jobs/calibration, not just "the last test
// happened to succeed".
const testConnectionStatus = ref<'idle' | 'connecting' | 'success' | 'error'>('idle')
const testConnectionMessage = ref('')
const saveProfileMessage = ref('')
const sshConnected = ref(false)

async function loadSSHProfiles() {
  try {
    sshProfiles.value = await listSSHProfiles()
  } catch {
    // Non-fatal — the saved-connections dropdown just stays empty.
  }
}
onMounted(loadSSHProfiles)

// Restores "Bağlı" state after a page reload — the backend connection
// itself survives a frontend refresh (it lives on the service, not this
// component), so without this the UI would wrongly show "disconnected"
// while a job could still silently reuse the still-open connection.
onMounted(async () => {
  try {
    const status = await getSSHConnectionStatus()
    if (status.connected) {
      sshConnected.value = true
      testConnectionStatus.value = 'success'
    }
  } catch {
    // Non-fatal — worst case the button just offers to (re)connect.
  }
})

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

function sshConnectPayload() {
  return selectedProfileId.value
    ? { origin: 'ssh' as const, sshProfileId: selectedProfileId.value }
    : {
        origin: 'ssh' as const,
        sshHost: sshHost.value.trim(),
        sshPort: sshPort.value,
        sshUsername: sshUsername.value.trim(),
        sshAuthMode: sshAuthMode.value,
        sshPassword: sshAuthMode.value === 'password' ? sshPassword.value : undefined,
        sshPrivateKey: sshAuthMode.value === 'key' ? sshPrivateKey.value : undefined,
      }
}

// "Bağlantıyı Kur" — opens a connection that stays alive on the backend
// (see ConnectSSH in remote_scan_ssh.go) and is reused by every scan job
// and calibration run targeting the same server, instead of reconnecting
// from scratch each time. Only "Bağlantıyı Kes" (or cancelling a running
// scan — see cancelScan) closes it again.
async function connectSSHConnection() {
  testConnectionStatus.value = 'connecting'
  testConnectionMessage.value = ''
  try {
    await apiConnectSSH(sshConnectPayload())
    testConnectionStatus.value = 'success'
    sshConnected.value = true
  } catch (err) {
    testConnectionStatus.value = 'error'
    sshConnected.value = false
    testConnectionMessage.value = err instanceof BulkPortAuditApiError ? err.message : 'Bağlantı kurulamadı.'
  }
}

async function disconnectSSHConnection() {
  try {
    await apiDisconnectSSH()
  } catch {
    // Best-effort — the backend connection is torn down either way once
    // the process notices it's unused; the UI shouldn't block on this.
  }
  sshConnected.value = false
  testConnectionStatus.value = 'idle'
  testConnectionMessage.value = ''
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
// Proof-of-life for the SSH tunnel itself: actual bytes/sec read off its
// stdout, reported once a second by the backend regardless of whether a
// port was just found — scan progress can legitimately sit still between
// finds, but this keeps moving the whole time the connection is alive.
const remoteBytesPerSec = ref<number | null>(null)
// Set when one half of a hybrid/dual run fails — non-fatal (the other half
// keeps going, the job still finishes and emits "done"), but the failed
// half's stat tiles would otherwise just sit frozen with no explanation
// (see backend's errorEvent/runDualAudit — this is exactly the "SSH died 5
// seconds in but the UI showed nothing for 2 minutes" bug being fixed).
const localError = ref('')
const remoteError = ref('')
// liveFound only ever grows during a scan (once per open port found) and a
// full port-range scan against a target with many open ports can push
// thousands of entries. Two things used to make that catastrophic:
// unshift() is O(n) per call (shifts the whole array every time), and the
// hybrid split further ran a full .filter() over the whole array on every
// single insert — together an O(n²) blowup that pegged the render thread
// and made the whole window feel frozen, not just this table. Now: push()
// (O(1) amortized) instead of unshift, an occasional batch trim instead of
// trimming every push, and every derived list/table works off a capped,
// already-reversed slice so their cost stays bounded regardless of how
// many ports the scan actually finds. liveFoundTotal tracks the true
// count separately, since the array itself is capped and no longer 1:1
// with "how many ports found so far".
const LIVE_FOUND_DISPLAY_CAP = 100
const LIVE_FOUND_KEEP = 300
const LIVE_FOUND_TRIM_AT = 600
const liveFound = ref<{ ip: string; port: number; deviceName: string; source?: 'local' | 'remote' }[]>([])
const liveFoundTotal = ref(0)
const liveFoundDisplay = computed(() => liveFound.value.slice(-LIVE_FOUND_DISPLAY_CAP).reverse())

// "Her İkisi" mode: the same (ip, port) can be reported open by BOTH
// sides — one row per (ip, port) combination, updated in place as the
// second side confirms it, rather than one row per raw port_open event
// (which would show the exact same finding twice, in two separate tables).
// dualFoundIndex maps "ip:port" -> its index in dualFound so a later event
// for an already-seen pair updates that row instead of appending a
// duplicate; it's a plain (non-reactive) Map used only as a lookup, not
// rendered directly.
type DualFoundEntry = { ip: string; port: number; deviceName: string; local: boolean; remote: boolean }
const DUAL_FOUND_TRIM_AT = 800
const DUAL_FOUND_KEEP = 400
const dualFound = ref<DualFoundEntry[]>([])
const dualFoundIndex = new Map<string, number>()
const dualFoundDisplay = computed(() => dualFound.value.slice(-LIVE_FOUND_DISPLAY_CAP).reverse())

function dualStatus(entry: DualFoundEntry): 'both' | 'local' | 'remote' {
  if (entry.local && entry.remote) return 'both'
  return entry.local ? 'local' : 'remote'
}

function dualStatusLabel(entry: DualFoundEntry): string {
  const status = dualStatus(entry)
  return status === 'both' ? 'Ortak' : status === 'local' ? 'Sadece Yerel' : 'Sadece Uzak Sunucu'
}

// Bulunan Açık Port sayısı "Her İkisi" modunda ortak bir toplam OLARAK
// gösterilmemeli — aynı (ip, port) hem yerelde hem uzak sunucuda
// bulunduysa liveFoundTotal onu İKİ KEZ sayar (her taraf kendi olayını
// gönderir), "ortak toplam" etiketi bu yüzden yanıltıcıydı. dualFound zaten
// (ip, port) başına tek satır tutuyor (bkz. onPortOpen), o yüzden gerçek
// yerelde/uzak sunucuda/ortak sayıları oradan hesaplanır.
const dualPortStats = computed(() => {
  let localOnly = 0
  let remoteOnly = 0
  let both = 0
  for (const f of dualFound.value) {
    if (f.local && f.remote) both++
    else if (f.local) localOnly++
    else remoteOnly++
  }
  return { local: localOnly + both, remote: remoteOnly + both, both }
})

// Splits a dual-mode target's two port lists into the three categories the
// final report shows as separate colored columns.
function dualPortCategories(target: { openPortsLocal?: number[]; openPortsRemote?: number[] }): { both: number[]; local: number[]; remote: number[] } {
  const localSet = new Set(target.openPortsLocal ?? [])
  const remoteSet = new Set(target.openPortsRemote ?? [])
  const both: number[] = []
  const local: number[] = []
  const remote: number[] = []
  for (const port of localSet) {
    if (remoteSet.has(port)) both.push(port)
    else local.push(port)
  }
  for (const port of remoteSet) {
    if (!localSet.has(port)) remote.push(port)
  }
  both.sort((a, b) => a - b)
  local.sort((a, b) => a - b)
  remote.sort((a, b) => a - b)
  return { both, local, remote }
}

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
let stopCalibration: (() => void) | null = null

function phaseLabel(phase: 'rtt' | 'ramp' | 'refine'): string {
  return phase === 'rtt' ? 'RTT ölçümü' : phase === 'ramp' ? 'hız rampası' : 'ince arama'
}

// Her girilen IP için bir kutucuk, kutucuk içinde o IP'nin ölçüldüğü
// her yol (yerel/uzak sunucu — "Her İkisi" modunda ikisi birden aynı anda
// ölçülür) kendi canlı adım listesini ve sonunda tek bir azami hızı taşır.
// "live" en fazla 3 eleman tutar (kayan pencere — yeni adım geldikçe en
// eskisi düşer), "final" set edilince (o yolun ölçümü bittiğinde) "live"
// artık gösterilmez, sadece azami hız kalır — bkz. calibrationBoxDisplay.
type CalibSourceState = {
  live: { phase: 'rtt' | 'ramp' | 'refine'; step: number; rate: number; degraded: boolean }[]
  final: { rate: number; timeoutMs: number; timeoutCalibrated: boolean } | null
}
type CalibBoxState = {
  ip: string
  deviceName: string
  sources: Partial<Record<'local' | 'remote', CalibSourceState>>
}
const CALIB_LIVE_WINDOW = 3
const calibrationBoxes = ref<Map<string, CalibBoxState>>(new Map())

// calibrating.value true + hiçbir kaynağı henüz "final" olmamış bir kutucuk
// hâlâ "Hesaplanıyor..." gösterir; tüm kaynakları bitmiş ya da tarama tümden
// durmuş/hata almış bir kutucukta bu not kaybolur.
function calibBoxPending(box: CalibBoxState): boolean {
  if (!calibrating.value) return false
  const sources = Object.values(box.sources)
  if (!sources.length) return true
  return sources.some((s) => s && !s.final)
}

function calibActiveSources(box: CalibBoxState): ('local' | 'remote')[] {
  return (['local', 'remote'] as const).filter((s) => box.sources[s])
}

function sourceLabel(source: 'local' | 'remote' | undefined): string {
  return source === 'remote' ? 'Uzak Sunucu' : 'Yerel'
}

// Karma modda her bulunan port kendi kaynağını (source) taşır. Yerel/SSH
// modunda backend source göndermez (tek bir yoldan taranıyor zaten) — bu
// durumda kaynak, seçili tarama kaynağından çıkarılır, tablo her zaman
// tutarlı bir "Kaynak" sütunu gösterebilsin diye.
function liveSource(f: { source?: 'local' | 'remote' }): 'local' | 'remote' {
  return f.source ?? (origin.value === 'ssh' ? 'remote' : 'local')
}

// Karma modda yerel ve uzak sunucu tamamen farklı hedef gruplarını (yurt
// içi / yurt dışı) tarıyor — tek bir listede karışık göstermek yerine iki
// ayrı tabloya bölünüyor, "hangi port nereden bulundu" sorusu bir Kaynak
// sütununa bakmadan, doğrudan hangi tabloda olduğuna bakarak cevaplanabilsin.
// liveFoundDisplay is already capped (see its definition) — filtering that
// instead of the raw liveFound keeps this bounded too.
const localLiveFound = computed(() => liveFoundDisplay.value.filter((f) => liveSource(f) === 'local'))
const remoteLiveFound = computed(() => liveFoundDisplay.value.filter((f) => liveSource(f) === 'remote'))

// Final rapordaki hedefler source alanı taşımaz (sadece canlı port_open
// olayları taşır) ama karma modda isDomestic zaten source ile birebir
// örtüşür (yurt içi -> yerel, yurt dışı -> uzak sunucu); yerel/SSH modunda
// da tüm hedefler zaten tek bir yoldan tarandığı için origin'e bakmak yeterli.
function targetSource(target: { isDomestic: boolean }): 'local' | 'remote' {
  if (origin.value === 'hybrid') return target.isDomestic ? 'local' : 'remote'
  return origin.value === 'ssh' ? 'remote' : 'local'
}

async function runCalibration() {
  const cleanDevices = buildCleanDevices()
  if (!cleanDevices.length) return

  calibrating.value = true
  calibrationError.value = ''
  calibrationSummary.value = null
  calibrationProgressText.value = 'Başlatılıyor...'
  // Girilen her IP için baştan bir kutucuk oluşturulur (henüz hiç kaynak
  // ölçülmeye başlamamış olsa bile) — kutucuklar "sırada" görünsün diye,
  // ilk olayı bekleyip aniden belirmesinler diye.
  calibrationBoxes.value = new Map(
    cleanDevices.flatMap((d) => d.ip_addresses.map((ip) => [ip, { ip, deviceName: d.device_name, sources: {} }] as const)),
  )

  try {
    // Aynı istek şekli (origin + SSH alanları dahil) gerçek taramayla
    // paylaşılır — yurt dışı hedefler artık gerçek taramanın kullanacağı
    // aynı yoldan (yerel ya da SSH sunucusu üzerinden) ölçülür.
    const { jobId } = await createCalibrationJob(buildRequest())
    stopCalibration = streamCalibrationJob(jobId, {
      onTargetProgress: (targetIndex, targetCount, ip, phase, step, rate, degraded, source) => {
        calibrationProgressText.value = `Hedef ${targetIndex + 1}/${targetCount} (${ip}) — ${sourceLabel(source)} — ${phaseLabel(phase)}, adım ${step}`
        const box = calibrationBoxes.value.get(ip)
        if (!box) return
        let s = box.sources[source]
        if (!s) {
          s = { live: [], final: null }
          box.sources[source] = s
        }
        // Sadece hız rampası/ince arama adımları burada anlamlı — RTT
        // fazının test ettiği bir "hız" yok, o yüzden kayan pencereye
        // eklenmiyor (yine de box.sources[source] üstte oluşturulur ki
        // "Hesaplanıyor..." notu RTT aşamasında da görünsün).
        if (phase === 'ramp' || phase === 'refine') {
          s.live.push({ phase, step, rate, degraded })
          if (s.live.length > CALIB_LIVE_WINDOW) s.live = s.live.slice(-CALIB_LIVE_WINDOW)
        }
      },
      onTargetResult: (targetIndex, ip, result, source) => {
        const box = calibrationBoxes.value.get(ip)
        if (!box) return
        // Bu yolun ölçümü bitti — canlı adım listesi tamamen kaldırılır,
        // yerine sadece azami desteklenen hız yazılır.
        box.sources[source] = {
          live: [],
          final: { rate: result.recommendedRatePerSecond, timeoutMs: result.recommendedDialTimeoutMs, timeoutCalibrated: result.timeoutCalibrated },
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
// Kalibrasyonun bulduğu değer, o hedefler için ölçülmüş gerçek GÜVENLİ
// TAVAN — yani "Hızlı" tam olarak bu. Optimum/Yavaş, aynı ölçümün daha
// temkinli kesirleri: hız düşürülür, yanıt bekleme süresi de orantılı
// olarak uzatılır (düşük hızda zaten daha bol zaman var, kısa timeout'ta
// ısrar etmenin bir faydası yok).
const presetsFromCalibration = ref(false)
function applyCalibrationToSettings() {
  if (!calibrationSummary.value) return
  const c = calibrationSummary.value

  ratePresets.value = {
    fast: {
      label: 'Hızlı',
      rate: roundRate(c.recommendedTargetRateLimit),
      domesticMs: c.recommendedDialTimeoutDomesticMs,
      intlMs: c.recommendedDialTimeoutInternationalMs,
    },
    optimum: {
      label: 'Optimum',
      rate: roundRate(c.recommendedTargetRateLimit * 0.6),
      domesticMs: Math.round(c.recommendedDialTimeoutDomesticMs * 1.3),
      intlMs: Math.round(c.recommendedDialTimeoutInternationalMs * 1.3),
    },
    slow: {
      label: 'Yavaş',
      rate: roundRate(c.recommendedTargetRateLimit * 0.3),
      domesticMs: Math.round(c.recommendedDialTimeoutDomesticMs * 1.6),
      intlMs: Math.round(c.recommendedDialTimeoutInternationalMs * 1.6),
    },
  }
  presetsFromCalibration.value = true
  applyRatePreset('fast')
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

function formatBytesPerSec(bytesPerSec: number): string {
  if (bytesPerSec < 1024) return `${bytesPerSec} B/sn`
  if (bytesPerSec < 1024 * 1024) return `${(bytesPerSec / 1024).toFixed(1)} KB/sn`
  return `${(bytesPerSec / (1024 * 1024)).toFixed(1)} MB/sn`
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

const localRemainingSeconds = computed<number | null>(() =>
  localPortsTotal.value > 0 ? estimateRemainingSeconds(localPortsDone.value, localPortsTotal.value) : null,
)
const remoteRemainingSeconds = computed<number | null>(() =>
  remotePortsTotal.value > 0 ? estimateRemainingSeconds(remotePortsDone.value, remotePortsTotal.value) : null,
)

// Yerel ve uzak sunucu aynı anda başlasa da bağımsız hızlarda ilerlediği
// için biri diğerinden çok önce bitebilir — bu durumda o tarafın "geçen
// süre" sayacı kendi bittiği anda donar (elapsedSeconds'ı izlemeye devam
// etmez), böylece "5 dk sürdü" gibi anlamlı, sabit bir değer kalır, hâlâ
// çalışan tarafla birlikte artmaya devam etmez. Aynı zamanda ikisinin de
// job başlangıcından itibaren gerçekten aynı anda saymaya başladığını
// görsel olarak kanıtlar.
const localElapsedFrozenAt = ref<number | null>(null)
const remoteElapsedFrozenAt = ref<number | null>(null)
const localElapsedSeconds = computed(() => localElapsedFrozenAt.value ?? elapsedSeconds.value)
const remoteElapsedSeconds = computed(() => remoteElapsedFrozenAt.value ?? elapsedSeconds.value)

// Yerelin kendi "canlı" göstergesi — SSH tarafının bayt/sn'sine karşılık
// gelen bir ölçü yok (doğrudan bu süreçten dial atılıyor, okunacak bir
// SSH borusu yok), bunun yerine saniyedeki gerçek port denemesi say
// gösteriliyor: aynı "bağlantı gerçekten hareket ediyor mu" sorusunun
// yerel karşılığı.
const localRatePerSec = ref<number | null>(null)
let previousLocalPortsDone = 0

async function start() {
  if (running.value || !hasAnyIP.value) return
  error.value = ''
  portsDone.value = 0
  portsTotal.value = 0
  localPortsDone.value = 0
  localPortsTotal.value = 0
  remotePortsDone.value = 0
  remotePortsTotal.value = 0
  remoteBytesPerSec.value = null
  localError.value = ''
  remoteError.value = ''
  localElapsedFrozenAt.value = null
  remoteElapsedFrozenAt.value = null
  localRatePerSec.value = null
  previousLocalPortsDone = 0
  liveFound.value = []
  liveFoundTotal.value = 0
  dualFound.value = []
  dualFoundIndex.clear()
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
          localRatePerSec.value = Math.max(0, done - previousLocalPortsDone)
          previousLocalPortsDone = done
          localPortsDone.value = done
          localPortsTotal.value = total
          if (done >= total && total > 0 && localElapsedFrozenAt.value === null) {
            localElapsedFrozenAt.value = elapsedSeconds.value
          }
        } else if (source === 'remote') {
          remotePortsDone.value = done
          remotePortsTotal.value = total
          if (done >= total && total > 0 && remoteElapsedFrozenAt.value === null) {
            remoteElapsedFrozenAt.value = elapsedSeconds.value
          }
        } else {
          portsDone.value = done
          portsTotal.value = total
        }
      },
      onPortOpen: (ip, port, deviceName, source) => {
        liveFoundTotal.value++
        liveFound.value.push({ ip, port, deviceName, source })
        // Trim in batches rather than every push — keeps the common case
        // O(1) instead of paying an O(n) shift/slice on every single port
        // found.
        if (liveFound.value.length > LIVE_FOUND_TRIM_AT) {
          liveFound.value = liveFound.value.slice(-LIVE_FOUND_KEEP)
        }

        if (origin.value === 'dual') {
          const key = `${ip}:${port}`
          const existingIndex = dualFoundIndex.get(key)
          if (existingIndex !== undefined) {
            const entry = dualFound.value[existingIndex]
            if (source === 'remote') entry.remote = true
            else entry.local = true
          } else {
            dualFound.value.push({ ip, port, deviceName, local: source !== 'remote', remote: source === 'remote' })
            dualFoundIndex.set(key, dualFound.value.length - 1)
          }
          if (dualFound.value.length > DUAL_FOUND_TRIM_AT) {
            dualFound.value = dualFound.value.slice(-DUAL_FOUND_KEEP)
            dualFoundIndex.clear()
            dualFound.value.forEach((entry, i) => dualFoundIndex.set(`${entry.ip}:${entry.port}`, i))
          }
        }
      },
      onThroughput: (bytesPerSec) => {
        remoteBytesPerSec.value = bytesPerSec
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
      onError: (message, source) => {
        if (source === 'local') {
          localError.value = message
        } else if (source === 'remote') {
          remoteError.value = message
        } else {
          error.value = message
          running.value = false
          stopTicker()
        }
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
  // "İptal" is also where the persistent SSH connection's lifetime ends —
  // it stays open across the whole scan (reused, not reconnected — see
  // connectSSHConnection) precisely until the user cancels.
  if (sshConnected.value) {
    disconnectSSHConnection()
  }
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

// Rapor CSV/PDF/Word arasında paylaşılan tek bir veri kaynağından üretilir —
// "Her İkisi" (dual) modunda tek bir "Açık Portlar" sütunu yanıltıcı olurdu
// (bkz. dualPortCategories), o yüzden o modda üç ayrı sütuna (Ortak/Sadece
// Yerel/Sadece Uzak Sunucu) bölünür; diğer modlarda tek "Açık Portlar" +
// "Kaynak" sütunu yeterli. groups, dışa aktarımların hepsinin ekrandaki
// Bayi > Müşteri gruplamasıyla birebir aynı sırada/başlıkta çıkması için
// groupedReport ile aynı hiyerarşiyi taşır.
type ExportGroup = { dealerName: string; customerName: string; rows: string[][] }
function buildExportData(): { headers: string[]; groups: ExportGroup[]; isDual: boolean } {
  const isDual = origin.value === 'dual'
  const headers = isDual
    ? ['Cihaz', 'IP', 'Konum', 'Ortak Portlar', 'Sadece Yerel', 'Sadece Uzak Sunucu']
    : ['Cihaz', 'IP', 'Konum', 'Kaynak', 'Açık Portlar']

  const groups: ExportGroup[] = []
  for (const dealer of groupedReport.value) {
    for (const customer of dealer.customers) {
      const rows: string[][] = []
      for (const target of customer.targets) {
        const location = target.isDomestic ? 'Yurt İçi' : 'Yurt Dışı'
        if (isDual) {
          const cats = dualPortCategories(target)
          rows.push([
            target.deviceName || '—',
            target.ip,
            location,
            cats.both.join(', ') || '—',
            cats.local.join(', ') || '—',
            cats.remote.join(', ') || '—',
          ])
        } else {
          rows.push([target.deviceName || '—', target.ip, location, sourceLabel(targetSource(target)), target.openPorts.join(', ')])
        }
      }
      if (rows.length) {
        groups.push({ dealerName: dealer.dealerName || '(Bayi belirtilmemiş)', customerName: customer.customerName || '(Müşteri belirtilmemiş)', rows })
      }
    }
  }
  return { headers, groups, isDual }
}

function exportFileName(ext: string): string {
  return `port-denetim-raporu-${new Date().toISOString().slice(0, 10)}.${ext}`
}

function exportCSV() {
  if (!result.value) return
  const { headers, groups } = buildExportData()
  const rows = [['Bayi', 'Müşteri', ...headers]]
  for (const group of groups) {
    for (const row of group.rows) rows.push([group.dealerName, group.customerName, ...row])
  }
  const csv = rows.map((row) => row.map((cell) => `"${cell.replace(/"/g, '""')}"`).join(',')).join('\r\n')
  // BOM olmadan Excel dosyayı Latin-1 sanıp Türkçe karakterleri (ş, ğ, ı, ç,
  // ö, ü) bozuk gösterir — bu üç bayt Excel'e "bu dosya UTF-8" der.
  const blob = new Blob(['﻿' + csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = exportFileName('csv')
  link.click()
  URL.revokeObjectURL(url)
}

// jsPDF'in yerleşik standart fontları (Helvetica) yalnızca Windows-1252
// kodlamasını destekler — bu kodlamada ü/ö/ç var ama Türkçe'ye özgü ğ, ş ve
// noktasız/noktalı büyük İ/ı yok. Özel bir Unicode font gömmek yerine (ki
// dosya boyutunu ciddi artırır), sadece PDF çıktısında bu birkaç harf en
// yakın ASCII karşılığına çevrilir — CSV ve Word çıktısı zaten tam Türkçe.
function turkishToPdfSafe(text: string): string {
  return text
    .replace(/ğ/g, 'g').replace(/Ğ/g, 'G')
    .replace(/ş/g, 's').replace(/Ş/g, 'S')
    .replace(/ı/g, 'i').replace(/İ/g, 'I')
}

function exportPDF() {
  if (!result.value) return
  const { headers, groups } = buildExportData()
  const doc = new jsPDF({ orientation: 'landscape' })
  const title = turkishToPdfSafe('Port Denetim Raporu')
  const dateLabel = turkishToPdfSafe(`Olusturulma: ${new Date().toLocaleString('tr-TR')}`)

  doc.setFontSize(16)
  doc.text(title, 14, 15)
  doc.setFontSize(10)
  doc.setTextColor(120)
  doc.text(dateLabel, 14, 21)
  doc.setTextColor(0)

  let cursorY = 27
  if (!groups.length) {
    doc.setFontSize(11)
    doc.text(turkishToPdfSafe('Acik port bulunamadi.'), 14, cursorY)
  }
  for (const group of groups) {
    const heading = turkishToPdfSafe(`${group.dealerName} — ${group.customerName}`)
    doc.setFontSize(12)
    doc.text(heading, 14, cursorY)
    autoTable(doc, {
      startY: cursorY + 3,
      head: [headers.map(turkishToPdfSafe)],
      body: group.rows.map((row) => row.map(turkishToPdfSafe)),
      styles: { fontSize: 8, cellPadding: 2 },
      headStyles: { fillColor: [37, 99, 235] },
      margin: { left: 14, right: 14 },
    })
    cursorY = (doc as jsPDF & { lastAutoTable: { finalY: number } }).lastAutoTable.finalY + 10
    if (cursorY > 180) {
      doc.addPage()
      cursorY = 15
    }
  }
  doc.save(exportFileName('pdf'))
}

async function exportDOCX() {
  if (!result.value) return
  const { headers, groups } = buildExportData()

  function headerCell(text: string): TableCell {
    return new TableCell({
      shading: { fill: '2563EB' },
      children: [new Paragraph({ children: [new TextRun({ text, bold: true, color: 'FFFFFF' })] })],
    })
  }
  function bodyCell(text: string): TableCell {
    return new TableCell({ children: [new Paragraph(text)] })
  }

  const children: (Paragraph | Table)[] = [
    new Paragraph({ text: 'Port Denetim Raporu', heading: HeadingLevel.HEADING_1 }),
    new Paragraph({ text: `Oluşturulma: ${new Date().toLocaleString('tr-TR')}` }),
  ]

  if (!groups.length) {
    children.push(new Paragraph({ text: 'Açık port bulunamadı.' }))
  }
  for (const group of groups) {
    children.push(new Paragraph({ text: `${group.dealerName} — ${group.customerName}`, heading: HeadingLevel.HEADING_2 }))
    children.push(
      new Table({
        width: { size: 100, type: WidthType.PERCENTAGE },
        rows: [
          new TableRow({ children: headers.map(headerCell) }),
          ...group.rows.map((row) => new TableRow({ children: row.map(bodyCell) })),
        ],
      }),
    )
  }

  const doc = new Document({ sections: [{ children }] })
  const blob = await Packer.toBlob(doc)
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = exportFileName('docx')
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

    <details class="audit-collapsible audit-devices" open>
      <summary>Cihazlar ({{ devices.length }})</summary>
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

        <div
          v-for="(_, ipIndex) in device.ip_addresses.slice(0, visibleIPCount(dIndex, device.ip_addresses.length))"
          :key="ipIndex"
          class="field-with-action audit-ip-row"
        >
          <input v-model="device.ip_addresses[ipIndex]" autocomplete="off" placeholder="88.225.227.23" />
          <button type="button" class="icon-button" :disabled="device.ip_addresses.length === 1" @click="removeIP(dIndex, ipIndex)">
            <Trash2 :size="14" />
          </button>
        </div>

        <button
          v-if="device.ip_addresses.length > IP_LIST_COLLAPSE_THRESHOLD"
          type="button"
          class="text-button"
          @click="toggleIPList(dIndex)"
        >
          <ChevronUp v-if="expandedIPLists.has(dIndex)" :size="14" />
          <ChevronDown v-else :size="14" />
          <span>{{ expandedIPLists.has(dIndex) ? 'IP Listesini Gizle' : `Tümünü Göster (${device.ip_addresses.length} IP)` }}</span>
        </button>

        <button type="button" class="text-button" @click="addIP(dIndex)">
          <Plus :size="14" />
          <span>IP Ekle</span>
        </button>
      </div>

      <button type="button" class="secondary-button" @click="addDevice">
        <Plus :size="16" />
        <span>Cihaz Ekle</span>
      </button>
    </details>

    <details class="audit-collapsible audit-json-import">
      <summary>JSON'dan İçe Aktar (opsiyonel)</summary>
      <textarea v-model="jsonImportText" rows="4" placeholder='{"devices": [{"device_name": "...", "customer_name": "...", "dealer_name": "...", "ip_addresses": ["..."]}]}'></textarea>
      <button type="button" class="secondary-button" @click="importFromJSON">
        <Upload :size="14" />
        <span>İçe Aktar (üzerine yazar)</span>
      </button>
      <p v-if="jsonImportError" class="inline-error">{{ jsonImportError }}</p>
    </details>

    <form class="mail-form" @submit.prevent="running ? cancelScan() : start()">
      <div class="field">
        <span>Kapsam</span>
        <div class="segmented-control audit-scope-presets">
          <button type="button" class="segmented-option" :class="{ active: portMode === 'common' }" :disabled="running" @click="portMode = 'common'">
            Yaygın Portlar
          </button>
          <button type="button" class="segmented-option" :class="{ active: portMode === 'full' }" :disabled="running" @click="portMode = 'full'">
            Tüm Portlar
          </button>
          <button type="button" class="segmented-option" :class="{ active: portMode === 'custom' }" :disabled="running" @click="portMode = 'custom'">
            Özel
          </button>
        </div>
      </div>
      <label v-if="portMode === 'custom'" class="field audit-scope-custom">
        <span>Portlar</span>
        <input v-model="customPorts" autocomplete="off" placeholder="22,80,443,1000-2000" :disabled="running" />
        <span class="receiver-address-meta">Virgülle ayrılmış port listesi ve/veya aralık ("başlangıç-bitiş") — ikisi birlikte de yazılabilir.</span>
      </label>
      <p v-if="portMode === 'common'" class="mail-receiver-status-note">Yaygın Portlar: ~240 iyi bilinen port, hızlı bir tarama için.</p>
      <p v-if="portMode === 'full'" class="mail-receiver-status-note">
        Tüm Portlar (1-65535) seçildi — güvenli (düşük) bir hızla bu gerçekten saatler sürer, bu port taraması tespit sistemlerinden kaçınmanın doğal bedelidir. Hızlı ama daha görünür bir tarama istiyorsan hızı artırabilirsin.
      </p>

      <div class="field-row">
        <label class="field">
          <span>Hedef Başına Hız (port/saniye)</span>
          <input v-model.number="targetRateLimit" type="number" min="0.1" step="0.5" :disabled="running" />
        </label>
      </div>
      <div class="segmented-control audit-rate-presets">
        <button
          v-for="key in ratePresetOrder"
          :key="key"
          type="button"
          class="segmented-option"
          :class="{ active: activeRatePreset === key }"
          :disabled="running"
          @click="applyRatePreset(key)"
        >
          {{ ratePresets[key].label }}
        </button>
      </div>
      <span class="audit-preset-source">{{ presetsFromCalibration ? 'Sınırları Tespit Et sonucuna göre hesaplandı' : 'Varsayılan değerler' }}</span>
      <p class="mail-receiver-status-note">
        Her hedef IP kendi hızında, birbirinden bağımsız ve aynı anda taranır — düşük bir hız (ör. 2-5) her hedefin görünürdeki tarama izini düşük tutar, hedef sayısı arttıkça toplam hız da artar. Tahmini süre: <strong>{{ estimatedDuration }}</strong> ({{ estimatedPortCount }} port/hedef).
        Ön ayarlar hem hızı hem port yanıt bekleme sürelerini (aşağıdaki Gelişmiş Ayarlar) birlikte ayarlar — buradan seçtikten sonra istersen o ayarları elle de ince ayar yapabilirsin, değişiklik anında yansır.
      </p>
      <div class="field">
        <span>Tarama Kaynağı</span>
        <div class="segmented-control audit-origin-presets">
          <button type="button" class="segmented-option" :class="{ active: origin === 'local' }" :disabled="running" @click="origin = 'local'">
            Yerel
          </button>
          <button type="button" class="segmented-option" :class="{ active: origin === 'ssh' }" :disabled="running" @click="origin = 'ssh'">
            Uzak Sunucu (SSH)
          </button>
          <button type="button" class="segmented-option" :class="{ active: origin === 'hybrid' }" :disabled="running" @click="origin = 'hybrid'">
            Karma (Yurt İçi + Yurt Dışı)
          </button>
          <button type="button" class="segmented-option" :class="{ active: origin === 'dual' }" :disabled="running" @click="origin = 'dual'">
            Her İkisi (Karşılaştır)
          </button>
        </div>
      </div>
      <p v-if="origin === 'hybrid'" class="mail-receiver-status-note">
        Yurt içi (Türkiye) olarak tespit edilen hedefler bu bilgisayardan, yurt dışı hedefler ise aşağıdaki SSH sunucusundan — ikisi aynı anda, birbirinden bağımsız hızlarında taranır.
      </p>
      <p v-if="origin === 'dual'" class="mail-receiver-status-note">
        Yurt içi/yurt dışı ayrımı yapılmaz — <strong>her hedef hem bu bilgisayardan hem aşağıdaki SSH sunucusundan aynı anda taranır</strong>, aynı portun iki farklı konumdan açık görünüp görünmediğini karşılaştırabilesin diye (ör. bir güvenlik duvarı kuralının konuma göre farklı davranıp davranmadığını görmek için).
      </p>

      <template v-if="origin === 'ssh' || origin === 'hybrid' || origin === 'dual'">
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
          <button
            v-if="!sshConnected"
            type="button"
            class="secondary-button"
            :disabled="testConnectionStatus === 'connecting'"
            @click="connectSSHConnection"
          >
            <Plug :size="14" />
            <span>{{ testConnectionStatus === 'connecting' ? 'Bağlanılıyor...' : 'Bağlantıyı Kur' }}</span>
          </button>
          <button v-else type="button" class="secondary-button" @click="disconnectSSHConnection">
            <Plug :size="14" />
            <span>Bağlantıyı Kes</span>
          </button>
        </div>
        <p v-if="testConnectionStatus === 'success'" class="mail-receiver-status-note">
          ✓ Bağlı — bu bağlantı, iptal edene kadar kalibrasyon ve tarama işlerinde yeniden kurulmadan kullanılacak.
        </p>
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

      <details class="audit-collapsible audit-calibration">
        <summary>Sınırları Tespit Et (opsiyonel)</summary>
        <p class="mail-receiver-status-note">
          Taramadan önce her hedefe gerçek ölçüm denemeleri yapılır — gerçek gecikmeye (RTT) göre güvenli bir port yanıt bekleme süresi, ve hedef kademeli olarak zorlanarak güvenli bir azami hız önerilir. <strong>Bu, normal taramadan daha görünür/agresif bir test trafiğidir</strong> ve hedef başına birkaç on saniye sürebilir.
          <template v-if="origin === 'ssh' || origin === 'hybrid' || origin === 'dual'">
            Yurt dışı hedefler, gerçek tarama hangi yoldan geçecekse (yukarıdaki SSH sunucusu üzerinden) o yoldan ölçülür — bu sayede önerilen hız, yerelden değil gerçek bağlantı noktasından gözlenen gecikmeye göre belirlenir. <strong v-if="sshConnected">Az önce kurduğun bağlantı zaten açık — kalibrasyon yeniden bağlanmadan onu kullanacak.</strong>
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

        <section v-if="calibrationBoxes.size" class="audit-calibration-grid">
          <div v-for="box in calibrationBoxes.values()" :key="box.ip" class="audit-calibration-box">
            <div class="audit-calibration-box-head">
              <span class="dns-mono">{{ box.ip }}</span>
              <span v-if="box.deviceName" class="receiver-address-meta">{{ box.deviceName }}</span>
            </div>
            <p v-if="calibBoxPending(box)" class="mail-receiver-status-note audit-calib-pending">Hesaplanıyor...</p>

            <div v-for="src in calibActiveSources(box)" :key="src" class="audit-calibration-source" :class="src">
              <span class="audit-source-badge" :class="src">{{ sourceLabel(src) }}</span>

              <div v-if="box.sources[src]!.final" class="audit-calib-final">
                Maks. Hız: <strong>{{ box.sources[src]!.final!.rate.toFixed(1) }} port/sn</strong>
              </div>
              <ul v-else class="audit-calib-live-steps">
                <li v-for="(s, i) in box.sources[src]!.live" :key="i">
                  {{ phaseLabel(s.phase) }} adım {{ s.step }}: {{ s.rate.toFixed(1) }} port/sn
                  <span :class="s.degraded ? 'inline-error' : ''">{{ s.degraded ? '→ bozuldu' : '→ iyi' }}</span>
                </li>
                <li v-if="!box.sources[src]!.live.length" class="dns-empty">RTT ölçülüyor...</li>
              </ul>
            </div>
          </div>
        </section>

        <div v-if="calibrationSummary" class="audit-calibration-result">
          <table class="audit-report-table">
            <thead>
              <tr><th>IP</th><th>Konum</th><th>Kaynak</th><th>Önerilen Timeout (ms)</th><th>Önerilen Hız (port/sn)</th></tr>
            </thead>
            <tbody>
              <tr v-for="t in calibrationSummary.targets" :key="t.ip + ':' + t.source">
                <td class="dns-mono">{{ t.ip }}</td>
                <td>{{ t.isDomestic ? 'Yurt İçi' : 'Yurt Dışı' }}</td>
                <td><span class="audit-source-badge" :class="t.source">{{ sourceLabel(t.source) }}</span></td>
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

    <div class="audit-results-section">
    <p v-if="error" class="inline-error">{{ error }}</p>

    <div v-if="origin === 'hybrid' || origin === 'dual'" class="audit-throughput-row">
      <div
        v-if="localError || running || localRatePerSec !== null"
        class="audit-throughput-indicator"
        :class="{ live: !localError && localRatePerSec !== null && localRatePerSec > 0, connecting: !localError && localRatePerSec === null, failed: !!localError }"
      >
        <span class="audit-throughput-dot"></span>
        <span v-if="localError">
          {{ splitGroupLabels.statLabels.local }} — <strong>Hata: {{ localError }}</strong>
        </span>
        <span v-else-if="localRatePerSec === null">
          {{ splitGroupLabels.statLabels.local }} — <strong>Başlatılıyor...</strong>
        </span>
        <span v-else>
          {{ splitGroupLabels.statLabels.local }} {{ localRatePerSec > 0 ? 'Taranıyor' : 'Bekliyor' }}
          <strong>— {{ localRatePerSec }} port/sn</strong>
        </span>
      </div>
      <div
        v-if="remoteError || running || remoteBytesPerSec !== null"
        class="audit-throughput-indicator"
        :class="{ live: !remoteError && remoteBytesPerSec !== null && remoteBytesPerSec > 0, connecting: !remoteError && remoteBytesPerSec === null, failed: !!remoteError }"
      >
        <span class="audit-throughput-dot"></span>
        <span v-if="remoteError">
          {{ splitGroupLabels.statLabels.remote }} — <strong>Hata: {{ remoteError }}</strong>
        </span>
        <span v-else-if="remoteBytesPerSec === null">
          {{ splitGroupLabels.statLabels.remote }} — <strong>SSH Bağlanıyor / Ajan Kuruluyor...</strong>
        </span>
        <span v-else>
          {{ splitGroupLabels.statLabels.remote }} {{ remoteBytesPerSec > 0 ? 'Veri Aktarıyor' : 'Bağlı (Boşta)' }}
          <strong>— {{ formatBytesPerSec(remoteBytesPerSec) }}</strong>
        </span>
      </div>
    </div>

    <div
      v-if="origin === 'ssh' && (running || remoteBytesPerSec !== null)"
      class="audit-throughput-indicator"
      :class="{ live: remoteBytesPerSec !== null && remoteBytesPerSec > 0, connecting: remoteBytesPerSec === null }"
    >
      <span class="audit-throughput-dot"></span>
      <span v-if="remoteBytesPerSec === null">
        Uzak Sunucu — <strong>SSH Bağlanıyor / Ajan Kuruluyor...</strong>
      </span>
      <span v-else>
        Uzak Sunucu Bağlantısı {{ remoteBytesPerSec > 0 ? 'Veri Aktarıyor' : 'Bağlı (Boşta)' }}
        <strong>— {{ formatBytesPerSec(remoteBytesPerSec) }}</strong>
      </span>
    </div>

    <div v-if="(origin === 'hybrid' || origin === 'dual') && (running || localPortsTotal || remotePortsTotal)" class="audit-dual-stats">
      <div class="audit-dual-stats-col">
        <div class="stat-tile">
          <div class="stat-num">{{ localPortsDone }} / {{ localPortsTotal }}</div>
          <div class="stat-label">{{ splitGroupLabels.statLabels.local }}</div>
        </div>
        <div class="stat-tile">
          <div class="stat-num">{{ formatSeconds(localElapsedSeconds) }}</div>
          <div class="stat-label">{{ splitGroupLabels.statLabels.local }} — Geçen Süre</div>
        </div>
        <div class="stat-tile">
          <div class="stat-num">{{ localRemainingSeconds !== null ? '~' + formatSeconds(localRemainingSeconds) : '—' }}</div>
          <div class="stat-label">{{ splitGroupLabels.statLabels.local }} — Kalan Süre</div>
        </div>
      </div>
      <div class="audit-dual-stats-col">
        <div class="stat-tile">
          <div class="stat-num">{{ remotePortsDone }} / {{ remotePortsTotal }}</div>
          <div class="stat-label">{{ splitGroupLabels.statLabels.remote }}</div>
        </div>
        <div class="stat-tile">
          <div class="stat-num">{{ formatSeconds(remoteElapsedSeconds) }}</div>
          <div class="stat-label">{{ splitGroupLabels.statLabels.remote }} — Geçen Süre</div>
        </div>
        <div class="stat-tile">
          <div class="stat-num">{{ remoteRemainingSeconds !== null ? '~' + formatSeconds(remoteRemainingSeconds) : '—' }}</div>
          <div class="stat-label">{{ splitGroupLabels.statLabels.remote }} — Kalan Süre</div>
        </div>
      </div>
      <div class="audit-dual-stats-shared">
        <template v-if="origin === 'dual'">
          <div class="stat-tile">
            <div class="stat-num">{{ dualPortStats.local }}</div>
            <div class="stat-label">{{ splitGroupLabels.statLabels.local }} — Bulunan Açık Port</div>
          </div>
          <div class="stat-tile">
            <div class="stat-num">{{ dualPortStats.remote }}</div>
            <div class="stat-label">{{ splitGroupLabels.statLabels.remote }} — Bulunan Açık Port</div>
          </div>
          <div class="stat-tile">
            <div class="stat-num">{{ dualPortStats.both }}</div>
            <div class="stat-label">Ortak (İkisinde de) Açık Port</div>
          </div>
        </template>
        <div v-else class="stat-tile">
          <div class="stat-num">{{ liveFoundTotal }}</div>
          <div class="stat-label">Bulunan Açık Port (Toplam)</div>
        </div>
      </div>
    </div>

    <div v-else-if="running || portsTotal" class="ids-stats-row">
      <div class="stat-tile">
        <div class="stat-num">{{ portsDone }} / {{ portsTotal }}</div>
        <div class="stat-label">Taranan Port</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ liveFoundTotal }}</div>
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

    <section v-if="liveFoundTotal && origin === 'hybrid'" class="mail-receiver-mails audit-live-split">
      <h3 class="whois-section-title">Canlı Bulunanlar ({{ liveFoundTotal }})</h3>
      <div class="audit-live-split-grid">
        <div class="audit-live-group">
          <h4 class="audit-live-group-title local">
            <span class="audit-source-badge local">Yerel</span> {{ splitGroupLabels.qualifier.local }} ({{ localLiveFound.length }})
          </h4>
          <div class="audit-live-table-wrap">
            <table class="audit-report-table audit-live-table">
              <thead>
                <tr><th>Cihaz</th><th>IP Adresi</th><th>Port</th></tr>
              </thead>
              <tbody>
                <tr v-for="(f, i) in localLiveFound" :key="i">
                  <td>{{ f.deviceName || '—' }}</td>
                  <td class="dns-mono">{{ f.ip }}</td>
                  <td class="dns-mono">{{ f.port }}</td>
                </tr>
              </tbody>
            </table>
            <p v-if="!localLiveFound.length" class="dns-empty">Henüz yok.</p>
          </div>
        </div>

        <div class="audit-live-group">
          <h4 class="audit-live-group-title remote">
            <span class="audit-source-badge remote">Uzak Sunucu</span> {{ splitGroupLabels.qualifier.remote }} ({{ remoteLiveFound.length }})
          </h4>
          <div class="audit-live-table-wrap">
            <table class="audit-report-table audit-live-table">
              <thead>
                <tr><th>Cihaz</th><th>IP Adresi</th><th>Port</th></tr>
              </thead>
              <tbody>
                <tr v-for="(f, i) in remoteLiveFound" :key="i">
                  <td>{{ f.deviceName || '—' }}</td>
                  <td class="dns-mono">{{ f.ip }}</td>
                  <td class="dns-mono">{{ f.port }}</td>
                </tr>
              </tbody>
            </table>
            <p v-if="!remoteLiveFound.length" class="dns-empty">Henüz yok.</p>
          </div>
        </div>
      </div>
      <p v-if="liveFoundTotal > liveFoundDisplay.length" class="receiver-address-meta">En son {{ liveFoundDisplay.length }} sonuç gösteriliyor — tam liste tarama bitince aşağıdaki raporda.</p>
    </section>

    <!-- "Her İkisi" modu: tek tablo, her (IP, port) için tek satır — hem
         yerelde hem uzak sunucuda bulunmuşsa "Ortak" rengiyle, sadece
         birinde bulunmuşsa o tarafın rengiyle işaretlenir. İki ayrı tablo
         yerine tek tablo, aynı bulguyu iki kez göstermek yerine bir arada
         karşılaştırmayı kolaylaştırır. -->
    <section v-else-if="liveFoundTotal && origin === 'dual'" class="mail-receiver-mails">
      <h3 class="whois-section-title">Canlı Bulunanlar ({{ dualFound.length }})</h3>
      <div class="audit-live-table-wrap">
        <table class="audit-report-table audit-live-table">
          <thead>
            <tr><th>Cihaz</th><th>IP Adresi</th><th>Port</th><th>Durum</th></tr>
          </thead>
          <tbody>
            <tr v-for="(f, i) in dualFoundDisplay" :key="i">
              <td>{{ f.deviceName || '—' }}</td>
              <td class="dns-mono">{{ f.ip }}</td>
              <td class="dns-mono">{{ f.port }}</td>
              <td><span class="audit-dual-status-badge" :class="dualStatus(f)">{{ dualStatusLabel(f) }}</span></td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="dualFound.length > dualFoundDisplay.length" class="receiver-address-meta">En son {{ dualFoundDisplay.length }} sonuç gösteriliyor — tam liste tarama bitince aşağıdaki raporda.</p>
    </section>

    <section v-else-if="liveFoundTotal" class="mail-receiver-mails">
      <h3 class="whois-section-title">Canlı Bulunanlar ({{ liveFoundTotal }})</h3>
      <div class="audit-live-table-wrap">
        <table class="audit-report-table audit-live-table">
          <thead>
            <tr><th>Cihaz</th><th>IP Adresi</th><th>Port</th></tr>
          </thead>
          <tbody>
            <tr v-for="(f, i) in liveFoundDisplay" :key="i">
              <td>{{ f.deviceName || '—' }}</td>
              <td class="dns-mono">{{ f.ip }}</td>
              <td class="dns-mono">{{ f.port }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="liveFoundTotal > liveFoundDisplay.length" class="receiver-address-meta">En son {{ liveFoundDisplay.length }} sonuç gösteriliyor — tam liste tarama bitince aşağıdaki raporda.</p>
    </section>

    <section v-if="result" class="audit-report">
      <div class="receiver-mails-head">
        <h3 class="whois-section-title">Rapor</h3>
        <div class="audit-export-buttons">
          <button type="button" class="secondary-button" @click="exportCSV">
            <FileSpreadsheet :size="14" />
            <span>CSV</span>
          </button>
          <button type="button" class="secondary-button" @click="exportPDF">
            <FileText :size="14" />
            <span>PDF</span>
          </button>
          <button type="button" class="secondary-button" @click="exportDOCX">
            <Download :size="14" />
            <span>Word</span>
          </button>
        </div>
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
          <table v-if="expandedGroups.has(dealer.dealerName + '|' + customer.customerName) && origin === 'dual'" class="audit-report-table">
            <thead>
              <tr>
                <th>Cihaz</th><th>IP</th><th>Konum</th>
                <th><span class="audit-dual-status-badge both">Ortak</span></th>
                <th><span class="audit-dual-status-badge local">Sadece Yerel</span></th>
                <th><span class="audit-dual-status-badge remote">Sadece Uzak Sunucu</span></th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="target in customer.targets" :key="target.ip">
                <td>{{ target.deviceName }}</td>
                <td class="dns-mono">{{ target.ip }}</td>
                <td>{{ target.isDomestic ? 'Yurt İçi' : 'Yurt Dışı' }}</td>
                <td class="dns-mono">
                  <span v-for="p in dualPortCategories(target).both" :key="p" class="audit-port-chip both">{{ p }}</span>
                  <span v-if="!dualPortCategories(target).both.length" class="dns-empty">—</span>
                </td>
                <td class="dns-mono">
                  <span v-for="p in dualPortCategories(target).local" :key="p" class="audit-port-chip local">{{ p }}</span>
                  <span v-if="!dualPortCategories(target).local.length" class="dns-empty">—</span>
                </td>
                <td class="dns-mono">
                  <span v-for="p in dualPortCategories(target).remote" :key="p" class="audit-port-chip remote">{{ p }}</span>
                  <span v-if="!dualPortCategories(target).remote.length" class="dns-empty">—</span>
                </td>
              </tr>
            </tbody>
          </table>
          <table v-else-if="expandedGroups.has(dealer.dealerName + '|' + customer.customerName)" class="audit-report-table">
            <thead>
              <tr>
                <th>Cihaz</th><th>IP</th><th>Konum</th><th>Kaynak</th><th>Açık Portlar</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="target in customer.targets" :key="target.ip">
                <td>{{ target.deviceName }}</td>
                <td class="dns-mono">{{ target.ip }}</td>
                <td>{{ target.isDomestic ? 'Yurt İçi' : 'Yurt Dışı' }}</td>
                <td>
                  <span class="audit-source-badge" :class="targetSource(target)">{{ sourceLabel(targetSource(target)) }}</span>
                </td>
                <td class="dns-mono">{{ target.openPorts.join(', ') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <div v-if="!running && !result && !liveFoundTotal" class="audit-empty-state">
      <ScanSearch :size="28" />
      <p>Tarama başladığında ilerleme, canlı bulunan portlar ve rapor burada görünecek.</p>
    </div>
    </div>
  </section>
</template>
