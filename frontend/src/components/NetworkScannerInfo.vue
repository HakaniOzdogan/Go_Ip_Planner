<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Alive',
    detail: 'At least one of a handful of common ports (80, 443, 22, 445, 3389) answered — the host is reachable.',
  },
  {
    term: 'No response',
    detail: 'None of the probe ports answered before the timeout — the host may be off, firewalled, or simply not using those ports.',
  },
  {
    term: 'How the check works',
    detail: 'Each host in the target list is probed concurrently with a short timeout, the same TCP-dial approach as Port Checker, just run across many addresses at once.',
  },
  {
    term: 'Target formats',
    detail: 'A CIDR block ("192.168.1.0/24"), a full range ("172.19.128.1-172.19.143.254") or a last-octet shorthand ("192.168.1.1-254") — comma-separate several to scan them one after another.',
  },
  {
    term: 'Live results',
    detail: 'Hosts appear in the table as soon as they respond, not in address order — so the scan stays useful to watch even before it finishes.',
  },
  {
    term: 'Device (MAC / vendor)',
    detail: 'Only ever shown for hosts on your local network segment — MAC addresses come from the OS ARP table, which never has entries for a different subnet or a remote host.',
  },
  {
    term: 'Device type badge',
    detail: 'A best-effort guess from the vendor, hostname and open ports — not a verified fact. Two hosts with identical open ports will get the same guess even if they are different devices.',
  },
  {
    term: 'Responsible use',
    detail: 'Only scan networks you own or have explicit permission to test — scanning others without consent can be considered abuse.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>Network Scanner Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
