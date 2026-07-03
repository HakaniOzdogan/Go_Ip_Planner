<script setup lang="ts">
import { RefreshCcw, Star } from '@lucide/vue'
import type { HistoryItem } from '../types/ipCalculation'

defineProps<{
  items: HistoryItem[]
  loading: boolean
}>()

const emit = defineEmits<{
  refresh: []
  open: [HistoryItem]
}>()
</script>

<template>
  <section class="history-panel">
    <button class="secondary-button full-width" type="button" :disabled="loading" @click="emit('refresh')">
      <RefreshCcw :size="16" />
      <span>{{ loading ? 'Loading' : 'Refresh' }}</span>
    </button>

    <div v-if="items.length" class="history-list">
      <button v-for="item in items" :key="item.id" class="history-item" type="button" @click="emit('open', item)">
        <span class="history-network">{{ item.network }}</span>
        <span class="history-meta">
          {{ item.address }}/{{ item.mask }}
          <Star v-if="item.isFavorite" :size="13" />
        </span>
      </button>
    </div>
    <p v-else class="empty-state">No saved calculations.</p>
  </section>
</template>
