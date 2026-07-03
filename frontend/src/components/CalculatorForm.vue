<script setup lang="ts">
import { computed } from 'vue'
import { Calculator, Eraser, Play, Sparkles } from '@lucide/vue'
import type { CalculateRequest } from '../types/ipCalculation'

const model = defineModel<CalculateRequest>({ required: true })
defineProps<{ loading: boolean }>()
const emit = defineEmits<{
  submit: [CalculateRequest]
  example: []
}>()

const canSubmit = computed(() => model.value.address.trim() !== '' && model.value.mask.trim() !== '')

function clearForm() {
  model.value = {
    address: '',
    mask: '',
    secondaryMask: '',
    saveHistory: true,
  }
}
</script>

<template>
  <form class="panel calculator-form" @submit.prevent="emit('submit', model)">
    <div class="panel-title">
      <Calculator :size="18" />
      <h2>Calculator</h2>
    </div>

    <label class="field">
      <span>Address</span>
      <input v-model="model.address" autocomplete="off" placeholder="192.168.0.1" />
    </label>

    <div class="field-row">
      <label class="field">
        <span>Netmask</span>
        <input v-model="model.mask" autocomplete="off" placeholder="24" />
      </label>
      <label class="field">
        <span>Split mask</span>
        <input v-model="model.secondaryMask" autocomplete="off" placeholder="26" />
      </label>
    </div>

    <label class="check-row">
      <input v-model="model.saveHistory" type="checkbox" />
      <span>Save history</span>
    </label>

    <div class="button-row">
      <button class="primary-button" type="submit" :disabled="!canSubmit || loading">
        <Play :size="16" />
        <span>{{ loading ? 'Calculating' : 'Calculate' }}</span>
      </button>
      <button class="icon-button" type="button" title="Clear" @click="clearForm">
        <Eraser :size="17" />
      </button>
      <button class="icon-button" type="button" title="Example" @click="emit('example')">
        <Sparkles :size="17" />
      </button>
    </div>
  </form>
</template>
