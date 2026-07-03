<script setup lang="ts">
import type { BinaryView } from '../types/ipCalculation'

defineProps<{ binary: BinaryView }>()
</script>

<template>
  <code class="binary-line" :title="binary.full">
    <span class="network-bits">{{ binary.networkPart }}</span>
    <span class="host-bits">{{ binary.hostPart }}</span>
  </code>
</template>
