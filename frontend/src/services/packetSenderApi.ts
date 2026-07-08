import type { ApiError } from '../types/ipCalculation'
import type { PacketInfo } from '../types/packetCapture'
import type { PacketSendRequest, SendEvent } from '../types/packetSender'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class PacketSenderApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'PacketSenderApiError'
    this.code = error.code
    this.details = error.details
  }
}

export type SendStreamHandlers = {
  onSent?: (packet: PacketInfo) => void
  onReply?: (packet: PacketInfo) => void
  onTimeout?: (message?: string) => void
  onDone?: () => void
  onError?: (message: string) => void
}

// streamSend is the same EventSource-based pattern as packetCaptureApi.ts's
// streamCapture — one GET request both injects the packet and streams back
// whatever reply (if any) arrives, ending in "timeout", "done", or "error".
export function streamSend(input: PacketSendRequest, handlers: SendStreamHandlers): () => void {
  const params = new URLSearchParams({
    interface: input.interface,
    protocol: input.protocol,
    dstIp: input.dstIp,
    dstPort: String(input.dstPort),
  })
  if (input.srcPort) params.set('srcPort', String(input.srcPort))
  if (input.flags?.length) params.set('flags', input.flags.join(','))
  if (input.seq) params.set('seq', String(input.seq))
  if (input.ack) params.set('ack', String(input.ack))
  if (input.payload) params.set('payload', input.payload)

  const source = new EventSource(`${API_BASE}/api/v1/packet-sender/send?${params.toString()}`)

  source.onmessage = (message) => {
    const event: SendEvent = JSON.parse(message.data)
    if (event.type === 'sent') {
      handlers.onSent?.(event.packet)
    } else if (event.type === 'reply') {
      handlers.onReply?.(event.packet)
    } else if (event.type === 'timeout') {
      handlers.onTimeout?.(event.message)
      source.close()
    } else if (event.type === 'done') {
      handlers.onDone?.()
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message)
      source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the packet sender stream.')
    source.close()
  }

  return () => source.close()
}
