<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Certificate chain',
    detail: 'A certificate is only trusted if it was signed by another trusted certificate, all the way up to a self-signed "root" that your operating system already trusts. That path is the chain.',
  },
  {
    term: 'Chain trusted',
    detail: 'The signature at every link in the chain checks out, up to a root your system recognizes. This can be true even for a certificate that is expired or for the wrong hostname — it only speaks to who signed it.',
  },
  {
    term: 'Hostname match',
    detail: 'A separate check from chain trust: does the certificate actually cover the domain you asked about? A perfectly valid certificate for a different site will fail this.',
  },
  {
    term: 'Self-signed',
    detail: 'The certificate was signed by its own key rather than a recognized CA — common for local development, always a warning sign on a public site.',
  },
  {
    term: 'Protocol / cipher suite',
    detail: 'Which version of TLS was negotiated and which encryption algorithm is protecting the connection. TLS 1.0/1.1 are considered outdated.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>SSL Checker Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
