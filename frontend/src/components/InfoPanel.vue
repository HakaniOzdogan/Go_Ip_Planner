<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'CIDR prefix',
    detail: 'The number after the slash (e.g. /24) counts the network bits. The remaining bits identify hosts inside that network.',
  },
  {
    term: 'Netmask vs wildcard',
    detail: 'The netmask marks network bits with 1s (255.255.255.0). The wildcard is its bitwise inverse (0.0.0.255) and is used in ACLs.',
  },
  {
    term: 'Usable hosts',
    detail: 'Usable addresses = 2^(32 - prefix) - 2, since the first address is the network id and the last is the broadcast.',
  },
  {
    term: 'Private ranges (RFC 1918)',
    detail: '10.0.0.0/8, 172.16.0.0/12 and 192.168.0.0/16 are reserved for private networks and are never routed on the public internet.',
  },
  {
    term: 'Split mask',
    detail: 'Applying a longer prefix than the base network divides it into 2^(splitPrefix - basePrefix) equal-sized subnets.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>Subnetting Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
