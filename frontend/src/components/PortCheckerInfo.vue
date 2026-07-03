<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Open',
    detail: 'The TCP handshake completed — a service is actively listening on this port.',
  },
  {
    term: 'Closed',
    detail: 'The host responded but refused the connection — nothing is listening there.',
  },
  {
    term: 'Filtered',
    detail: 'No response before the timeout — likely a firewall silently dropping the packets.',
  },
  {
    term: 'How the check works',
    detail: 'Each check performs a real TCP dial (3-way handshake) through the OS network stack — no raw packets, no elevated privileges needed.',
  },
  {
    term: 'Responsible use',
    detail: 'Only scan hosts you own or have explicit permission to test — scanning others without consent can be considered abuse.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>Port Checker Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
