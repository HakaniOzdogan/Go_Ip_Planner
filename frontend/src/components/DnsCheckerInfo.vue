<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Propagation',
    detail: 'When you change a DNS record, the update does not reach every resolver on earth instantly — each one caches the old answer until its TTL expires. "Propagated" here means every resolver checked already agrees on the new value.',
  },
  {
    term: 'Why so many resolvers?',
    detail: 'A single lookup only shows what your own ISP\'s resolver currently has cached. Querying several independent, unrelated providers at once is what actually reveals whether a change has spread or is still mid-rollout.',
  },
  {
    term: 'Record type',
    detail: 'A/AAAA point a name at an IPv4/IPv6 address, CNAME aliases it to another name, MX lists mail servers, TXT holds arbitrary text (often SPF/DKIM/verification strings), and NS lists the authoritative name servers for the domain.',
  },
  {
    term: 'Not found vs. error',
    detail: '"Not found" means the resolver reached an authoritative answer of "no such record" — that is a real, valid response. "Error" means the query itself failed (timeout, network issue), which says nothing about whether the record exists.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>DNS Checker Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
