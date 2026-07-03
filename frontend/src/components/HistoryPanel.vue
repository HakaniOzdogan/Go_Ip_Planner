<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ChevronLeft, ChevronRight, RefreshCcw, Star } from '@lucide/vue'
import type { HistoryItem } from '../types/ipCalculation'

const PAGE_SIZE = 15

const props = defineProps<{
  items: HistoryItem[]
  loading: boolean
}>()

const emit = defineEmits<{
  refresh: []
  open: [HistoryItem]
}>()

const page = ref(0)

const pageCount = computed(() => Math.max(1, Math.ceil(props.items.length / PAGE_SIZE)))
const pagedItems = computed(() => {
  const start = page.value * PAGE_SIZE
  return props.items.slice(start, start + PAGE_SIZE)
})

watch(
  () => props.items.length,
  () => {
    if (page.value > pageCount.value - 1) page.value = pageCount.value - 1
  },
)

function prevPage() {
  if (page.value > 0) page.value -= 1
}

function nextPage() {
  if (page.value < pageCount.value - 1) page.value += 1
}
</script>

<template>
  <section class="history-panel">
    <button class="secondary-button full-width" type="button" :disabled="loading" @click="emit('refresh')">
      <RefreshCcw :size="16" />
      <span>{{ loading ? 'Loading' : 'Refresh' }}</span>
    </button>

    <div v-if="items.length" class="history-list">
      <button v-for="item in pagedItems" :key="item.id" class="history-item" type="button" @click="emit('open', item)">
        <span class="history-network">{{ item.network }}</span>
        <span class="history-meta">
          {{ item.address }}/{{ item.mask }}
          <Star v-if="item.isFavorite" :size="13" />
        </span>
      </button>
    </div>
    <p v-else class="empty-state">No saved calculations.</p>

    <div v-if="pageCount > 1" class="history-pager">
      <button class="icon-button" type="button" title="Previous page" :disabled="page === 0" @click="prevPage">
        <ChevronLeft :size="16" />
      </button>
      <span>Page {{ page + 1 }} / {{ pageCount }}</span>
      <button
        class="icon-button"
        type="button"
        title="Next page"
        :disabled="page === pageCount - 1"
        @click="nextPage"
      >
        <ChevronRight :size="16" />
      </button>
    </div>
  </section>
</template>
