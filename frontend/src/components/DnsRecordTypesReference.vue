<script setup lang="ts">
import { ListTree } from '@lucide/vue'
import { dnsRecordTypeInfo, dnsRecordTypeOrder } from '../data/dnsRecordTypes'

const recordTypes = dnsRecordTypeOrder.map((type) => dnsRecordTypeInfo[type])
</script>

<template>
  <section class="panel dns-record-h-panel">
    <div class="panel-title">
      <ListTree :size="18" />
      <h2>DNS Record Types</h2>
    </div>
    <p class="dns-record-ref-intro">Select the record whose propagation status you want to check. Each one answers a different question about a domain:</p>
    <div class="dns-record-h-grid">
      <div v-for="info in recordTypes" :key="info.type" class="dns-record-h-card">
        <div class="dns-record-ref-head">
          <span class="dns-record-ref-type">{{ info.type }}</span>
          <span class="dns-record-ref-expansion">{{ info.expansion }}</span>
        </div>
        <p class="dns-record-ref-short">{{ info.short }}</p>
        <p class="dns-record-ref-long">{{ info.long }}</p>
      </div>
    </div>
  </section>
</template>
