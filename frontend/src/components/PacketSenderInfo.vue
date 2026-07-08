<script setup lang="ts">
import { BookOpen } from '@lucide/vue'

const notes = [
  {
    term: 'Source is automatic',
    detail: 'The source IP, MAC, and (unless you set one) port are always taken from the interface you pick — you can never type in a different source address, so this can\'t be used to spoof one.',
  },
  {
    term: 'LAN vs. internet destinations',
    detail: 'If the destination is on the same local network, its MAC is resolved directly. Otherwise the packet is addressed to your default gateway at the Ethernet level, exactly like normal routed traffic.',
  },
  {
    term: 'TCP flags',
    detail: 'SYN starts a connection, ACK acknowledges data, FIN closes gracefully, RST aborts abruptly, PSH pushes data immediately, URG marks urgent data.',
  },
  {
    term: 'Why a SYN-ACK often gets an instant RST',
    detail: 'Your OS\'s own TCP stack doesn\'t know about a hand-built connection, so when it sees a reply to one, it typically resets it automatically — the same limitation hping/scapy have. This tool only shows what actually crossed the wire, it doesn\'t try to work around that.',
  },
  {
    term: 'Broadcast destinations',
    detail: 'Sending to the subnet\'s broadcast address (e.g. 192.168.1.255) or 255.255.255.255 reaches every device on the local network at once — the destination MAC becomes ff:ff:ff:ff:ff:ff instead of one ARP-resolved device, and any number of different hosts can reply, each shown as its own row.',
  },
  {
    term: 'Visible in Packet Capture too',
    detail: 'Npcap captures both outgoing and incoming traffic on an interface, so if you have a Packet Capture session running on the same interface, the packet you send (and any reply) will show up there as well.',
  },
  {
    term: 'Responsible use',
    detail: 'Only send crafted packets to hosts and networks you own or have explicit permission to test.',
  },
]
</script>

<template>
  <section class="panel info-panel">
    <div class="panel-title">
      <BookOpen :size="18" />
      <h2>Packet Sender Notes</h2>
    </div>
    <dl class="info-list">
      <div v-for="note in notes" :key="note.term">
        <dt>{{ note.term }}</dt>
        <dd>{{ note.detail }}</dd>
      </div>
    </dl>
  </section>
</template>
