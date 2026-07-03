<script setup lang="ts">
import type { SubnetResult } from '../types/ipCalculation'

defineProps<{
  subnets: SubnetResult[]
  selectedIndex: number | null
}>()

const emit = defineEmits<{ select: [number] }>()
</script>

<template>
  <div v-if="subnets.length" class="subnet-map">
    <button
      v-for="(subnet, index) in subnets.slice(0, 32)"
      :key="subnet.network"
      class="subnet-block"
      :class="{ selected: selectedIndex === index }"
      type="button"
      @click="emit('select', index)"
    >
      <span>{{ subnet.network }}</span>
      <small>{{ subnet.hostsPerNet.toLocaleString() }} hosts</small>
    </button>
    <div v-if="subnets.length > 32" class="map-overflow">+{{ subnets.length - 32 }}</div>
  </div>
  <p v-else class="empty-state">No subnet blocks.</p>
</template>
