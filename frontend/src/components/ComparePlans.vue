<script setup lang="ts">
import { ref } from 'vue'
import { GitCompareArrows } from '@lucide/vue'
import { comparePlans } from '../services/ipCalculationApi'
import type { ComparePlansResponse } from '../types/ipCalculation'

const props = defineProps<{
  address: string
  mask: string
  secondaryMask: string
}>()

const compareA = ref(props.secondaryMask || '25')
const compareB = ref('26')
const loading = ref(false)
const response = ref<ComparePlansResponse | null>(null)
const error = ref('')

async function submit() {
  loading.value = true
  error.value = ''
  try {
    response.value = await comparePlans([
      { label: 'Plan A', address: props.address, mask: props.mask, secondaryMask: compareA.value },
      { label: 'Plan B', address: props.address, mask: props.mask, secondaryMask: compareB.value },
    ])
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Compare failed.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="panel compare-panel">
    <div class="panel-title">
      <GitCompareArrows :size="18" />
      <h2>Compare</h2>
    </div>

    <div class="compare-controls">
      <label class="field compact">
        <span>Plan A</span>
        <input v-model="compareA" />
      </label>
      <label class="field compact">
        <span>Plan B</span>
        <input v-model="compareB" />
      </label>
      <button class="secondary-button" type="button" :disabled="loading" @click="submit">
        <GitCompareArrows :size="16" />
        <span>{{ loading ? 'Comparing' : 'Run' }}</span>
      </button>
    </div>

    <div v-if="response" class="compare-results">
      <div v-for="plan in response.plans" :key="plan.label" class="compare-card">
        <span>{{ plan.label }}</span>
        <strong>{{ plan.subnetCount }} subnets</strong>
        <small>{{ plan.hostsPerSubnet.toLocaleString() }} hosts/subnet</small>
      </div>
    </div>
    <p v-if="error" class="inline-error">{{ error }}</p>
  </section>
</template>
