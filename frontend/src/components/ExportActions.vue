<script setup lang="ts">
import { Copy, Download, Link } from '@lucide/vue'
import { exportUrl } from '../services/ipCalculationApi'
import type { CalculationResponse } from '../types/ipCalculation'

const props = defineProps<{ response: CalculationResponse }>()

function copyLink() {
  void navigator.clipboard?.writeText(window.location.href)
}

function copySummary() {
  const result = props.response.result
  const text = [
    `Network: ${result.network.cidr}`,
    `Broadcast: ${result.broadcast.value}`,
    `Host range: ${result.hostMin.value} - ${result.hostMax.value}`,
    `Hosts/Net: ${result.hostsPerNet}`,
  ].join('\n')
  void navigator.clipboard?.writeText(text)
}
</script>

<template>
  <section class="action-strip">
    <button class="secondary-button" type="button" @click="copySummary">
      <Copy :size="16" />
      <span>Copy</span>
    </button>
    <button class="secondary-button" type="button" @click="copyLink">
      <Link :size="16" />
      <span>Link</span>
    </button>
    <a v-if="response.id" class="secondary-button" :href="exportUrl(response.id, 'json')">
      <Download :size="16" />
      <span>JSON</span>
    </a>
    <a v-if="response.id" class="secondary-button" :href="exportUrl(response.id, 'csv')">
      <Download :size="16" />
      <span>CSV</span>
    </a>
  </section>
</template>
