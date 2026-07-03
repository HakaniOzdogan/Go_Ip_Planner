<script setup lang="ts">
import { Copy } from '@lucide/vue'
import type { SubnetResult } from '../types/ipCalculation'

defineProps<{
  subnets: SubnetResult[]
  selectedIndex: number | null
}>()

const emit = defineEmits<{ select: [number] }>()

function copy(value: string) {
  void navigator.clipboard?.writeText(value)
}
</script>

<template>
  <section class="panel subnet-table-panel">
    <div class="panel-title">
      <h2>Subnet Table</h2>
      <span class="count-chip">{{ subnets.length }}</span>
    </div>

    <div v-if="subnets.length" class="table-scroll">
      <table class="subnet-table">
        <thead>
          <tr>
            <th>Network</th>
            <th>Broadcast</th>
            <th>HostMin</th>
            <th>HostMax</th>
            <th>Hosts</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(subnet, index) in subnets"
            :key="subnet.network"
            :class="{ selected: selectedIndex === index }"
            @click="emit('select', index)"
          >
            <td>{{ subnet.network }}</td>
            <td>{{ subnet.broadcast }}</td>
            <td>{{ subnet.hostMin }}</td>
            <td>{{ subnet.hostMax }}</td>
            <td>{{ subnet.hostsPerNet.toLocaleString() }}</td>
            <td>
              <button class="copy-button" type="button" title="Copy network" @click.stop="copy(subnet.network)">
                <Copy :size="14" />
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="empty-state">No split mask result.</p>
  </section>
</template>
