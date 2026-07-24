<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Activity, GitCompare, Globe, History, Inbox, Lock, Mail, Network, Plug, Radar, Radio, ScanSearch, Search, Send, ServerCog, ShieldAlert } from '@lucide/vue'
import CalculatorForm from './components/CalculatorForm.vue'
import ResultSummary from './components/ResultSummary.vue'
import SubnetTable from './components/SubnetTable.vue'
import SubnetMap from './components/SubnetMap.vue'
import HistoryPanel from './components/HistoryPanel.vue'
import HostPlanner from './components/HostPlanner.vue'
import InfoPanel from './components/InfoPanel.vue'
import PortChecker from './components/PortChecker.vue'
import PortCheckerInfo from './components/PortCheckerInfo.vue'
import CommonPortsReference from './components/CommonPortsReference.vue'
import ComparePlans from './components/ComparePlans.vue'
import ExportActions from './components/ExportActions.vue'
import NetworkScanner from './components/NetworkScanner.vue'
import NetworkScannerInfo from './components/NetworkScannerInfo.vue'
import SslChecker from './components/SslChecker.vue'
import SslCheckerInfo from './components/SslCheckerInfo.vue'
import DnsChecker from './components/DnsChecker.vue'
import DnsCheckerInfo from './components/DnsCheckerInfo.vue'
import DnsRecordTypesReference from './components/DnsRecordTypesReference.vue'
import WhoisChecker from './components/WhoisChecker.vue'
import WhoisCheckerInfo from './components/WhoisCheckerInfo.vue'
import PacketCapture from './components/PacketCapture.vue'
import PacketCaptureInfo from './components/PacketCaptureInfo.vue'
import PacketSender from './components/PacketSender.vue'
import PacketSenderInfo from './components/PacketSenderInfo.vue'
import MailSender from './components/MailSender.vue'
import MailSenderInfo from './components/MailSenderInfo.vue'
import MailReceiver from './components/MailReceiver.vue'
import MailReceiverInfo from './components/MailReceiverInfo.vue'
import IDSMonitor from './components/IDSMonitor.vue'
import IDSMonitorInfo from './components/IDSMonitorInfo.vue'
import BulkPortAudit from './components/BulkPortAudit.vue'
import BulkPortAuditInfo from './components/BulkPortAuditInfo.vue'
import {
  calculateIp,
  getCalculation,
  IpCalculationApiError,
  listCalculations,
} from './services/ipCalculationApi'
import type { CalculateRequest, CalculationResponse, HistoryItem } from './types/ipCalculation'

const initialForm = readQueryForm()
const form = ref<CalculateRequest>({
  address: initialForm.address || '192.168.0.1',
  mask: initialForm.mask || '24',
  secondaryMask: initialForm.secondaryMask || '26',
  saveHistory: true,
})

const result = ref<CalculationResponse | null>(null)
const history = ref<HistoryItem[]>([])
const loading = ref(false)
const historyLoading = ref(false)
const errorMessage = ref('')
const selectedSubnetIndex = ref<number | null>(0)

type TabName = 'calculator' | 'port-checker' | 'network-scanner' | 'ssl-checker' | 'dns-checker' | 'whois-checker' | 'packet-capture' | 'packet-sender' | 'mail-sender' | 'mail-receiver' | 'ids-monitor' | 'bulk-port-audit'
const activeTab = ref<TabName>('calculator')

// Tabs are shown/hidden with v-show (not v-if) so switching away from one
// never destroys it — a running Packet Capture, an in-progress scan, or a
// filled-in Packet Sender form all just keep going in the background. Each
// tab's actual component is still mounted lazily on first visit (v-if) via
// this set, so a tab the user never opens never fires its onMounted calls.
const visitedTabs = ref<Set<TabName>>(new Set())
watch(activeTab, (tab) => visitedTabs.value.add(tab), { immediate: true })

// The Packet Capture panel caps its own height to whatever the notes
// sidebar next to it naturally renders at, scrolling its own content
// internally instead of stretching the page taller as packets accumulate.
const packetCaptureSidebar = ref<HTMLElement | null>(null)
const packetCaptureSidebarHeight = ref<number | null>(null)
let packetCaptureSidebarObserver: ResizeObserver | null = null

watch(packetCaptureSidebar, (el) => {
  packetCaptureSidebarObserver?.disconnect()
  packetCaptureSidebarObserver = null
  if (!el) return
  packetCaptureSidebarObserver = new ResizeObserver(([entry]) => {
    packetCaptureSidebarHeight.value = entry.contentRect.height
  })
  packetCaptureSidebarObserver.observe(el)
})

onUnmounted(() => packetCaptureSidebarObserver?.disconnect())

const subnets = computed(() => result.value?.result.subnets ?? [])
const selectedSubnet = computed(() => {
  if (selectedSubnetIndex.value === null) return null
  return subnets.value[selectedSubnetIndex.value] ?? null
})

async function submit(input = form.value) {
  loading.value = true
  errorMessage.value = ''
  try {
    const payload = cleanInput(input)
    form.value = payload
    result.value = await calculateIp(payload)
    selectedSubnetIndex.value = 0
    syncQuery(payload)
    await refreshHistory()
  } catch (error) {
    errorMessage.value = readableError(error)
  } finally {
    loading.value = false
  }
}

async function refreshHistory() {
  historyLoading.value = true
  try {
    const response = await listCalculations()
    history.value = response.items
  } catch {
    history.value = []
  } finally {
    historyLoading.value = false
  }
}

async function loadHistoryItem(item: HistoryItem) {
  errorMessage.value = ''
  try {
    const response = await getCalculation(item.id)
    result.value = response
    form.value = {
      address: response.input.address,
      mask: response.input.mask,
      secondaryMask: response.input.secondaryMask ?? '',
      saveHistory: true,
    }
    selectedSubnetIndex.value = 0
    syncQuery(form.value)
  } catch (error) {
    errorMessage.value = readableError(error)
  }
}

function applySuggestion(prefix: number) {
  form.value = {
    ...form.value,
    secondaryMask: String(prefix),
  }
}

function applyExample() {
  void submit({
    address: '10.12.4.18',
    mask: '20',
    secondaryMask: '24',
    saveHistory: true,
  })
}

function cleanInput(input: CalculateRequest): CalculateRequest {
  return {
    address: input.address.trim(),
    mask: input.mask.trim(),
    secondaryMask: input.secondaryMask?.trim() || '',
    saveHistory: input.saveHistory ?? true,
  }
}

function readableError(error: unknown) {
  if (error instanceof IpCalculationApiError) return error.message
  if (error instanceof Error) return error.message
  return 'Request failed.'
}

function readQueryForm(): Partial<CalculateRequest> {
  const params = new URLSearchParams(window.location.search)
  return {
    address: params.get('ip') ?? '',
    mask: params.get('mask') ?? '',
    secondaryMask: params.get('secondary') ?? '',
  }
}

function syncQuery(input: CalculateRequest) {
  const params = new URLSearchParams()
  if (input.address) params.set('ip', input.address)
  if (input.mask) params.set('mask', input.mask)
  if (input.secondaryMask) params.set('secondary', input.secondaryMask)
  const query = params.toString()
  window.history.replaceState(null, '', query ? `?${query}` : window.location.pathname)
}

onMounted(async () => {
  await Promise.all([submit(form.value), refreshHistory()])
})
</script>

<template>
  <main class="app-shell">
    <section class="workbench">
      <div class="topbar">
        <div>
          <p class="eyebrow">IP Planner</p>
          <h1>Subnet Workbench</h1>
        </div>
        <div class="status-cluster">
          <span class="status-pill"><Activity :size="16" /> API-ready</span>
          <span class="status-pill"><ServerCog :size="16" /> Go + GORM</span>
        </div>
      </div>

      <nav class="tab-nav">
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'calculator' }"
          @click="activeTab = 'calculator'"
        >
          <Network :size="16" />
          <span>Subnet Calculator</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'port-checker' }"
          @click="activeTab = 'port-checker'"
        >
          <Plug :size="16" />
          <span>Port Checker</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'network-scanner' }"
          @click="activeTab = 'network-scanner'"
        >
          <Radar :size="16" />
          <span>Network Scanner</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'ssl-checker' }"
          @click="activeTab = 'ssl-checker'"
        >
          <Lock :size="16" />
          <span>SSL Checker</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'dns-checker' }"
          @click="activeTab = 'dns-checker'"
        >
          <Globe :size="16" />
          <span>DNS Checker</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'whois-checker' }"
          @click="activeTab = 'whois-checker'"
        >
          <Search :size="16" />
          <span>WHOIS Checker</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'packet-capture' }"
          @click="activeTab = 'packet-capture'"
        >
          <Radio :size="16" />
          <span>Packet Capture</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'packet-sender' }"
          @click="activeTab = 'packet-sender'"
        >
          <Send :size="16" />
          <span>Packet Sender</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'mail-sender' }"
          @click="activeTab = 'mail-sender'"
        >
          <Mail :size="16" />
          <span>Mail Sender</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'mail-receiver' }"
          @click="activeTab = 'mail-receiver'"
        >
          <Inbox :size="16" />
          <span>Mail Receiver</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'ids-monitor' }"
          @click="activeTab = 'ids-monitor'"
        >
          <ShieldAlert :size="16" />
          <span>IDS Monitor</span>
        </button>
        <button
          type="button"
          class="tab-button"
          :class="{ active: activeTab === 'bulk-port-audit' }"
          @click="activeTab = 'bulk-port-audit'"
        >
          <ScanSearch :size="16" />
          <span>Toplu Port Denetimi</span>
        </button>
      </nav>

      <div v-show="activeTab === 'calculator'" class="main-grid">
        <div class="control-column">
          <aside class="control-rail">
            <CalculatorForm
              v-model="form"
              :loading="loading"
              @submit="submit"
              @example="applyExample"
            />
            <HostPlanner
              :base-network="result?.result.network.cidr ?? ''"
              @apply-prefix="applySuggestion"
            />
          </aside>

          <InfoPanel />

          <aside class="history-rail">
            <div class="rail-title">
              <History :size="18" />
              <h2>History</h2>
            </div>
            <HistoryPanel
              :items="history"
              :loading="historyLoading"
              @refresh="refreshHistory"
              @open="loadHistoryItem"
            />
          </aside>
        </div>

        <div class="result-column">
          <section class="result-area">
            <div v-if="errorMessage" class="error-banner">{{ errorMessage }}</div>

            <ResultSummary v-if="result" :response="result" />

            <ExportActions v-if="result" :response="result" />

            <div v-if="result" class="split-layout">
              <section class="panel panel-map">
                <div class="panel-title">
                  <Network :size="18" />
                  <h2>Subnet Map</h2>
                </div>
                <SubnetMap
                  :subnets="subnets"
                  :selected-index="selectedSubnetIndex"
                  @select="selectedSubnetIndex = $event"
                />
              </section>

              <section class="panel panel-selected">
                <div class="panel-title">
                  <GitCompare :size="18" />
                  <h2>Selected Block</h2>
                </div>
                <dl v-if="selectedSubnet" class="detail-list">
                  <div><dt>Network</dt><dd>{{ selectedSubnet.network }}</dd></div>
                  <div><dt>Broadcast</dt><dd>{{ selectedSubnet.broadcast }}</dd></div>
                  <div><dt>Host range</dt><dd>{{ selectedSubnet.hostMin }} - {{ selectedSubnet.hostMax }}</dd></div>
                  <div><dt>Usable hosts</dt><dd>{{ selectedSubnet.hostsPerNet.toLocaleString() }}</dd></div>
                </dl>
                <p v-else class="empty-state">No subnet selected.</p>
              </section>
            </div>

            <SubnetTable
              v-if="result"
              :subnets="subnets"
              :selected-index="selectedSubnetIndex"
              @select="selectedSubnetIndex = $event"
            />

            <ComparePlans
              :address="form.address"
              :mask="form.mask"
              :secondary-mask="form.secondaryMask || '26'"
            />
          </section>
        </div>
      </div>

      <section v-show="activeTab === 'port-checker'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>Port Utilities</h2>
        </div>
        <template v-if="visitedTabs.has('port-checker')">
          <div class="tool-layout">
            <aside class="tool-sidebar">
              <PortCheckerInfo />
            </aside>
            <PortChecker />
          </div>

          <CommonPortsReference />
        </template>
      </section>

      <section v-show="activeTab === 'network-scanner'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>Network Scanner</h2>
        </div>
        <div v-if="visitedTabs.has('network-scanner')" class="tool-layout">
          <aside class="tool-sidebar">
            <NetworkScannerInfo />
          </aside>
          <NetworkScanner />
        </div>
      </section>

      <section v-show="activeTab === 'ssl-checker'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>SSL Checker</h2>
        </div>
        <div v-if="visitedTabs.has('ssl-checker')" class="tool-layout">
          <aside class="tool-sidebar">
            <SslCheckerInfo />
          </aside>
          <SslChecker />
        </div>
      </section>

      <section v-show="activeTab === 'dns-checker'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>DNS Checker</h2>
        </div>
        <div v-if="visitedTabs.has('dns-checker')" class="tool-layout dns-tool-layout">
          <aside class="tool-sidebar">
            <DnsCheckerInfo />
          </aside>
          <DnsChecker />
        </div>
        <DnsRecordTypesReference v-if="visitedTabs.has('dns-checker')" />
      </section>

      <section v-show="activeTab === 'whois-checker'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>WHOIS Checker</h2>
        </div>
        <div v-if="visitedTabs.has('whois-checker')" class="tool-layout">
          <aside class="tool-sidebar">
            <WhoisCheckerInfo />
          </aside>
          <WhoisChecker />
        </div>
      </section>

      <section v-show="activeTab === 'packet-capture'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>Packet Capture</h2>
        </div>
        <div v-if="visitedTabs.has('packet-capture')" class="tool-layout">
          <aside class="tool-sidebar" ref="packetCaptureSidebar">
            <PacketCaptureInfo />
          </aside>
          <PacketCapture :max-height="packetCaptureSidebarHeight" :active="activeTab === 'packet-capture'" />
        </div>
      </section>

      <section v-show="activeTab === 'packet-sender'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>Packet Sender</h2>
        </div>
        <div v-if="visitedTabs.has('packet-sender')" class="tool-layout">
          <aside class="tool-sidebar">
            <PacketSenderInfo />
          </aside>
          <PacketSender />
        </div>
      </section>

      <section v-show="activeTab === 'mail-sender'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>Mail Sender</h2>
        </div>
        <div v-if="visitedTabs.has('mail-sender')" class="tool-layout">
          <aside class="tool-sidebar">
            <MailSenderInfo />
          </aside>
          <MailSender />
        </div>
      </section>

      <section v-show="activeTab === 'mail-receiver'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>Mail Receiver</h2>
        </div>
        <div v-if="visitedTabs.has('mail-receiver')" class="tool-layout">
          <aside class="tool-sidebar">
            <MailReceiverInfo />
          </aside>
          <MailReceiver />
        </div>
      </section>

      <section v-show="activeTab === 'ids-monitor'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>IDS Monitor</h2>
        </div>
        <div v-if="visitedTabs.has('ids-monitor')" class="tool-layout">
          <aside class="tool-sidebar">
            <IDSMonitorInfo />
          </aside>
          <IDSMonitor />
        </div>
      </section>

      <section v-show="activeTab === 'bulk-port-audit'" class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>Toplu Port Denetimi</h2>
        </div>
        <div v-if="visitedTabs.has('bulk-port-audit')" class="tool-layout">
          <aside class="tool-sidebar">
            <BulkPortAuditInfo />
          </aside>
          <BulkPortAudit />
        </div>
      </section>
    </section>
  </main>
</template>
