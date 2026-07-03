<script setup lang="ts">
import { computed, ref } from 'vue'
import { ListOrdered } from '@lucide/vue'
import { commonPorts, portCategoryOrder, type PortCategory } from '../data/commonPorts'

const categoryFilters: ('All' | PortCategory)[] = ['All', ...portCategoryOrder]

const selectedCategory = ref<'All' | PortCategory>('All')
const query = ref('')

const filteredPorts = computed(() => {
  const q = query.value.trim().toLowerCase()
  return commonPorts.filter((p) => {
    if (selectedCategory.value !== 'All' && p.category !== selectedCategory.value) return false
    if (!q) return true
    return (
      String(p.port).includes(q) ||
      p.abbr.toLowerCase().includes(q) ||
      p.name.toLowerCase().includes(q)
    )
  })
})

const groups = computed(() =>
  portCategoryOrder
    .map((category) => ({ category, items: filteredPorts.value.filter((p) => p.category === category) }))
    .filter((group) => group.items.length > 0),
)
</script>

<template>
  <section class="panel common-ports-panel">
    <div class="panel-title">
      <ListOrdered :size="18" />
      <h2>Common Ports</h2>
    </div>

    <div class="filter-bar">
      <input
        v-model="query"
        class="filter-search"
        type="text"
        placeholder="Search port, abbreviation or name..."
      />
      <div class="filter-chips">
        <button
          v-for="cat in categoryFilters"
          :key="cat"
          type="button"
          class="secondary-button"
          :class="{ active: selectedCategory === cat }"
          @click="selectedCategory = cat"
        >
          {{ cat }}
        </button>
      </div>
    </div>

    <p v-if="!groups.length" class="empty-state">No ports match this filter.</p>

    <div v-for="group in groups" :key="group.category" class="common-ports-group">
      <h3 class="common-ports-category">{{ group.category }}</h3>
      <div class="common-ports-grid">
        <div v-for="item in group.items" :key="item.port" class="common-port-card">
          <span class="common-port-heading">
            <span class="common-port-number">{{ item.port }}</span>
            <span class="common-port-abbr">{{ item.abbr }}</span>
            <span class="common-port-fullname">{{ item.name }}</span>
          </span>
          <span class="common-port-desc">{{ item.desc }}</span>
        </div>
      </div>
    </div>
  </section>
</template>
