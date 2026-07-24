import type { LocalAddressInfo, MailReceiverEvent } from '../types/mailReceiver'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export async function getLocalAddressInfo(): Promise<LocalAddressInfo> {
  const response = await fetch(`${API_BASE}/api/v1/mail-receiver/address-info`)
  return response.json()
}

export type MailReceiverStreamHandlers = {
  onStarted?: () => void
  onConnection?: (event: Extract<MailReceiverEvent, { type: 'connection' }>) => void
  onLine?: (event: Extract<MailReceiverEvent, { type: 'line' }>) => void
  onMessage?: (event: Extract<MailReceiverEvent, { type: 'message' }>) => void
  onStopped?: (message?: string) => void
  onError?: (message: string) => void
}

// streamMailReceiver is the same EventSource-based pattern as
// packetCaptureApi.ts's streamCapture — connecting opens the listener on
// the backend, closing the returned cleanup function's EventSource is what
// actually stops it (the backend detects the disconnect via ctx.Done()).
export function streamMailReceiver(port: number, handlers: MailReceiverStreamHandlers): () => void {
  const params = new URLSearchParams({ port: String(port) })
  const source = new EventSource(`${API_BASE}/api/v1/mail-receiver/stream?${params.toString()}`)

  source.onmessage = (message) => {
    const event: MailReceiverEvent = JSON.parse(message.data)
    if (event.type === 'started') {
      handlers.onStarted?.()
    } else if (event.type === 'connection') {
      handlers.onConnection?.(event)
    } else if (event.type === 'line') {
      handlers.onLine?.(event)
    } else if (event.type === 'message') {
      handlers.onMessage?.(event)
    } else if (event.type === 'stopped') {
      handlers.onStopped?.(event.message)
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message)
      source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the mail receiver stream.')
    source.close()
  }

  return () => source.close()
}
