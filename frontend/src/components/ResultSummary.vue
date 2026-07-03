<script setup lang="ts">
import { CheckCircle2, Copy, LockKeyhole, UnlockKeyhole } from '@lucide/vue'
import type { CalculationResponse, IPLine } from '../types/ipCalculation'
import BinaryLine from './BinaryLine.vue'

const props = defineProps<{ response: CalculationResponse }>()

const rows = [
  ['Address', props.response.result.address],
  ['Netmask', props.response.result.netmask],
  ['Wildcard', props.response.result.wildcard],
  ['Network', props.response.result.network],
  ['Broadcast', props.response.result.broadcast],
  ['HostMin', props.response.result.hostMin],
  ['HostMax', props.response.result.hostMax],
] as Array<[string, IPLine & { cidr?: string; prefix?: number }]>

function copy(value: string) {
  void navigator.clipboard?.writeText(value)
}
</script>

<template>
  <section class="panel result-summary">
    <div class="summary-head">
      <div>
        <p class="eyebrow">Result</p>
        <h2>{{ response.result.network.cidr }}</h2>
      </div>
      <div class="privacy-pill" :class="{ private: response.result.isPrivate }">
        <LockKeyhole v-if="response.result.isPrivate" :size="16" />
        <UnlockKeyhole v-else :size="16" />
        <span>{{ response.result.isPrivate ? 'Private' : 'Public' }}</span>
      </div>
    </div>

    <div class="metric-grid">
      <div class="metric">
        <span>Hosts/Net</span>
        <strong>{{ response.result.hostsPerNet.toLocaleString() }}</strong>
      </div>
      <div class="metric">
        <span>Class</span>
        <strong>{{ response.result.className }}</strong>
      </div>
      <div class="metric">
        <span>Subnets</span>
        <strong>{{ response.result.subnetSummary.subnetCount || 0 }}</strong>
      </div>
      <div class="metric">
        <span>Total usable</span>
        <strong>{{ response.result.subnetSummary.totalUsableHosts.toLocaleString() }}</strong>
      </div>
    </div>

    <div class="line-list">
      <div v-for="[label, line] in rows" :key="label" class="result-line">
        <div class="line-main">
          <span>{{ label }}</span>
          <strong>{{ line.cidr ?? line.value }}</strong>
          <button class="copy-button" type="button" title="Copy" @click="copy(line.cidr ?? line.value)">
            <Copy :size="15" />
          </button>
        </div>
        <BinaryLine :binary="line.binary" />
      </div>
    </div>

    <div class="ok-line">
      <CheckCircle2 :size="16" />
      <span>{{ response.createdAt ? `Saved ${response.createdAt}` : 'Calculated' }}</span>
    </div>
  </section>
</template>
