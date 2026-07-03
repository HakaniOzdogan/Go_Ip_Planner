<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Activity, GitCompare, History, Network, ServerCog } from '@lucide/vue'
import CalculatorForm from './components/CalculatorForm.vue'
import ResultSummary from './components/ResultSummary.vue'
import SubnetTable from './components/SubnetTable.vue'
import SubnetMap from './components/SubnetMap.vue'
import HistoryPanel from './components/HistoryPanel.vue'
import HostPlanner from './components/HostPlanner.vue'
import InfoPanel from './components/InfoPanel.vue'
import PortChecker from './components/PortChecker.vue'
import ComparePlans from './components/ComparePlans.vue'
import ExportActions from './components/ExportActions.vue'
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

const resultAreaRef = ref<HTMLElement | null>(null)
const resultAreaHeight = ref<number | null>(null)
const isWideLayout = ref(true)
const historyRailStyle = computed(() => {
  if (!isWideLayout.value || resultAreaHeight.value === null) return {}
  return { maxHeight: `${resultAreaHeight.value}px` }
})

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

let resultAreaObserver: ResizeObserver | null = null
let layoutQuery: MediaQueryList | null = null

function updateLayoutMatch() {
  isWideLayout.value = layoutQuery?.matches ?? true
}

onMounted(async () => {
  await Promise.all([submit(form.value), refreshHistory()])

  layoutQuery = window.matchMedia('(min-width: 1241px)')
  updateLayoutMatch()
  layoutQuery.addEventListener('change', updateLayoutMatch)

  resultAreaObserver = new ResizeObserver((entries) => {
    resultAreaHeight.value = entries[0]?.contentRect.height ?? null
  })
  if (resultAreaRef.value) resultAreaObserver.observe(resultAreaRef.value)
})

onBeforeUnmount(() => {
  resultAreaObserver?.disconnect()
  layoutQuery?.removeEventListener('change', updateLayoutMatch)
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

      <div class="main-grid">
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

          <aside class="history-rail" :style="historyRailStyle">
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
          <section ref="resultAreaRef" class="result-area">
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

      <section class="tool-section">
        <div class="section-heading">
          <p class="eyebrow">Network Tools</p>
          <h2>Port Utilities</h2>
        </div>
        <div class="tool-grid">
          <PortChecker />
        </div>
      </section>
    </section>
  </main>
</template>
