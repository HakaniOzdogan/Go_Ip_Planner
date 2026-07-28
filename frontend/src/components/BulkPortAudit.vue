<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, ChevronUp, Download, Plus, ScanSearch, Square, Trash2, Upload } from '@lucide/vue'
import { createAuditJob, streamAuditJob, BulkPortAuditApiError } from '../services/bulkPortAuditApi'
import type { AuditDevice, BulkPortAuditResult, PortMode, ScanOrigin, SSHAuthMode } from '../types/bulkPortAudit'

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
const sshHost = ref('')
const sshPort = ref(22)
const sshUsername = ref('')
const sshAuthMode = ref<SSHAuthMode>('password')
const sshPassword = ref('')
const sshPrivateKey = ref('')

const running = ref(false)
const error = ref('')
const portsDone = ref(0)
const portsTotal = ref(0)
const liveFound = ref<{ ip: string; port: number; deviceName: string }[]>([])
const result = ref<BulkPortAuditResult | null>(null)
const expandedGroups = ref<Set<string>>(new Set())

let stop: (() => void) | null = null

function buildRequest() {
  const cleanDevices = devices.value
    .map((d) => ({
      device_name: d.device_name.trim(),
      customer_name: d.customer_name.trim(),
      dealer_name: d.dealer_name.trim(),
      ip_addresses: d.ip_addresses.map((ip) => ip.trim()).filter(Boolean),
    }))
    .filter((d) => d.ip_addresses.length > 0)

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
    sshHost: origin.value === 'ssh' ? sshHost.value.trim() : undefined,
    sshPort: origin.value === 'ssh' ? sshPort.value : undefined,
    sshUsername: origin.value === 'ssh' ? sshUsername.value.trim() : undefined,
    sshAuthMode: origin.value === 'ssh' ? sshAuthMode.value : undefined,
    sshPassword: origin.value === 'ssh' && sshAuthMode.value === 'password' ? sshPassword.value : undefined,
    sshPrivateKey: origin.value === 'ssh' && sshAuthMode.value === 'key' ? sshPrivateKey.value : undefined,
  }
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

async function start() {
  if (running.value || !hasAnyIP.value) return
  error.value = ''
  portsDone.value = 0
  portsTotal.value = 0
  liveFound.value = []
  result.value = null
  running.value = true
  try {
    const { jobId } = await createAuditJob(buildRequest())
    stop = streamAuditJob(jobId, {
      onStarted: (total) => {
        if (total) portsTotal.value = total
      },
      onProgress: (done, total) => {
        portsDone.value = done
        portsTotal.value = total
      },
      onPortOpen: (ip, port, deviceName) => {
        liveFound.value.unshift({ ip, port, deviceName })
      },
      onDone: (auditResult) => {
        result.value = auditResult
        running.value = false
      },
      onStopped: () => {
        running.value = false
      },
      onError: (message) => {
        error.value = message
        running.value = false
      },
    })
  } catch (err) {
    error.value = err instanceof BulkPortAuditApiError ? err.message : 'Tarama başlatılamadı.'
    running.value = false
  }
}

function cancelScan() {
  stop?.()
  stop = null
  running.value = false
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

    <section class="audit-json-import">
      <h3 class="whois-section-title">JSON'dan İçe Aktar (opsiyonel)</h3>
      <textarea v-model="jsonImportText" rows="4" placeholder='{"devices": [{"device_name": "...", "customer_name": "...", "dealer_name": "...", "ip_addresses": ["..."]}]}'></textarea>
      <button type="button" class="secondary-button" @click="importFromJSON">
        <Upload :size="14" />
        <span>İçe Aktar (üzerine yazar)</span>
      </button>
      <p v-if="jsonImportError" class="inline-error">{{ jsonImportError }}</p>
    </section>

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
          <input v-model.number="targetRateLimit" type="number" min="0.1" max="200" step="0.5" :disabled="running" />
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
          </select>
        </label>
      </div>

      <template v-if="origin === 'ssh'">
        <div class="field-row">
          <label class="field">
            <span>SSH Host</span>
            <input v-model="sshHost" autocomplete="off" placeholder="1.2.3.4" :disabled="running" />
          </label>
          <label class="field">
            <span>SSH Port</span>
            <input v-model.number="sshPort" type="number" min="1" max="65535" :disabled="running" />
          </label>
        </div>
        <div class="field-row">
          <label class="field">
            <span>Kullanıcı Adı</span>
            <input v-model="sshUsername" autocomplete="off" :disabled="running" />
          </label>
          <label class="field">
            <span>Kimlik Doğrulama</span>
            <select v-model="sshAuthMode" :disabled="running">
              <option value="password">Parola</option>
              <option value="key">Özel Anahtar</option>
            </select>
          </label>
        </div>
        <label v-if="sshAuthMode === 'password'" class="field">
          <span>Parola</span>
          <input v-model="sshPassword" type="password" autocomplete="off" :disabled="running" />
        </label>
        <label v-else class="field">
          <span>Özel Anahtar (PEM)</span>
          <textarea v-model="sshPrivateKey" rows="4" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" :disabled="running"></textarea>
        </label>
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

    <div v-if="running || portsTotal" class="ids-stats-row">
      <div class="stat-tile">
        <div class="stat-num">{{ portsDone }} / {{ portsTotal }}</div>
        <div class="stat-label">Taranan Port</div>
      </div>
      <div class="stat-tile">
        <div class="stat-num">{{ liveFound.length }}</div>
        <div class="stat-label">Bulunan Açık Port</div>
      </div>
    </div>

    <section v-if="liveFound.length" class="mail-receiver-mails">
      <h3 class="whois-section-title">Canlı Bulunanlar</h3>
      <ul class="receiver-conversation">
        <li v-for="(f, i) in liveFound.slice(0, 50)" :key="i" class="receiver-bubble">
          <strong>{{ f.deviceName || f.ip }}</strong> — {{ f.ip }}:{{ f.port }}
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
              <tr><th>Cihaz</th><th>IP</th><th>Konum</th><th>Açık Portlar</th></tr>
            </thead>
            <tbody>
              <tr v-for="target in customer.targets" :key="target.ip">
                <td>{{ target.deviceName }}</td>
                <td class="dns-mono">{{ target.ip }}</td>
                <td>{{ target.isDomestic ? 'Yurt İçi' : 'Yurt Dışı' }}</td>
                <td class="dns-mono">{{ target.openPorts.join(', ') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>
  </section>
</template>
