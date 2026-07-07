<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'What is a packet',
    detail: 'Every message on the network is broken into packets, each with header layers stacked inside it: Ethernet (which device), IP (which address), then TCP/UDP (which port/application).',
  },
  {
    term: 'Capture filter (BPF)',
    detail: 'The same syntax Wireshark itself uses to limit what gets captured, e.g. "tcp port 443", "host 192.168.1.1", "udp port 53". Leave it empty to capture everything.',
  },
  {
    term: 'TCP flags',
    detail: 'SYN starts a connection, ACK acknowledges data, FIN closes gracefully, RST aborts abruptly, PSH pushes data to the application immediately — the Info column shows whichever are set.',
  },
  {
    term: 'No payload shown',
    detail: 'Only header metadata (addresses, ports, protocol, length) is displayed — actual packet content is never shown or stored, by design.',
  },
  {
    term: 'Responsible use',
    detail: 'Only capture on networks and interfaces you own or have explicit permission to monitor — this sees real traffic, not just open/closed ports.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>Packet Capture Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
