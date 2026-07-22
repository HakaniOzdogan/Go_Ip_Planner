<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'What WHOIS shows',
    detail: 'Who registered a domain, through which registrar, when it was created/last updated/set to expire, and which name servers it delegates to — public registration data, not the site\'s hosting or content.',
  },
  {
    term: 'How the lookup chain works',
    detail: 'There is no single WHOIS server for every domain. This first asks IANA\'s root server which registry runs the TLD, asks that registry about the domain, then — for TLDs like .com/.net that use "thin" WHOIS — follows one more hop to the sponsoring registrar\'s own server, which is why you may see two or three servers listed above the results.',
  },
  {
    term: 'Why some fields are missing',
    detail: 'Since 2018, ICANN policy requires registrars to redact most personal registrant contact info (GDPR) — "REDACTED FOR PRIVACY" in place of a name/email is expected, not a bug. Some ccTLD registries also simply don\'t publish certain fields.',
  },
  {
    term: 'Why the raw response matters',
    detail: 'WHOIS has no fixed schema — every registry and registrar formats its reply differently. The fields above are a best-effort parse of common label spellings; the raw text underneath is the actual, unmodified server response.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>WHOIS Checker Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
