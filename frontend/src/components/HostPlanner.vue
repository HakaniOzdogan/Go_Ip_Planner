<script setup lang="ts">
import { ref } from 'vue'
import { Lightbulb, Wand2 } from '@lucide/vue'
import { suggestPlan } from '../services/ipCalculationApi'
import type { HostSuggestion } from '../types/ipCalculation'

const props = defineProps<{ baseNetwork: string }>()
const emit = defineEmits<{ applyPrefix: [number] }>()

const requiredHosts = ref(50)
const loading = ref(false)
const error = ref('')
const suggestion = ref<HostSuggestion | null>(null)

async function submit() {
  loading.value = true
  error.value = ''
  try {
    suggestion.value = await suggestPlan(requiredHosts.value, props.baseNetwork)
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Suggestion failed.'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="panel host-planner">
    <div class="panel-title">
      <Lightbulb :size="18" />
      <h2>Host Planner</h2>
    </div>

    <label class="field">
      <span>Required hosts</span>
      <input v-model.number="requiredHosts" min="1" type="number" />
    </label>

    <button class="secondary-button full-width" type="button" :disabled="loading" @click="submit">
      <Wand2 :size="16" />
      <span>{{ loading ? 'Checking' : 'Suggest prefix' }}</span>
    </button>

    <div v-if="suggestion" class="suggestion-box">
      <span>/{{ suggestion.suggestedPrefix }}</span>
      <strong>{{ suggestion.usableHosts.toLocaleString() }} usable</strong>
      <small>{{ suggestion.wastedHosts.toLocaleString() }} spare</small>
      <button class="text-button" type="button" @click="emit('applyPrefix', suggestion.suggestedPrefix)">
        Apply
      </button>
    </div>
    <p v-if="error" class="inline-error">{{ error }}</p>
  </section>
</template>
