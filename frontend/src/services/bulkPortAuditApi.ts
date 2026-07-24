import type { ApiError } from '../types/ipCalculation'
import type { BulkAuditEvent, BulkPortAuditRequest, CreateJobResponse } from '../types/bulkPortAudit'

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? ''

export class BulkPortAuditApiError extends Error {
  code: string
  details?: Record<string, unknown>

  constructor(error: ApiError) {
    super(error.message)
    this.name = 'BulkPortAuditApiError'
    this.code = error.code
    this.details = error.details
  }
}

export async function createAuditJob(req: BulkPortAuditRequest): Promise<CreateJobResponse> {
  const response = await fetch(`${API_BASE}/api/v1/bulk-audit/jobs`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(req),
  })
  if (!response.ok) {
    const payload = await response.json().catch(() => null)
    const error: ApiError = payload?.error ?? {
      code: 'REQUEST_FAILED',
      message: `Request failed with status ${response.status}`,
    }
    throw new BulkPortAuditApiError(error)
  }
  return response.json()
}

export type AuditStreamHandlers = {
  onStarted?: (portsTotal?: number) => void
  onProgress?: (portsDone: number, portsTotal: number) => void
  onPortOpen?: (ip: string, port: number, deviceName: string) => void
  onDone?: (result: import('../types/bulkPortAudit').BulkPortAuditResult) => void
  onStopped?: (message?: string) => void
  onError?: (message: string) => void
}

// streamAuditJob is the same EventSource pattern as packetCaptureApi.ts's
// streamCapture — connecting to a job's stream is what actually starts the
// scan running (see RunJob on the backend), closing the returned cleanup
// function stops it.
export function streamAuditJob(jobId: string, handlers: AuditStreamHandlers): () => void {
  const source = new EventSource(`${API_BASE}/api/v1/bulk-audit/jobs/${encodeURIComponent(jobId)}/stream`)

  source.onmessage = (message) => {
    const event: BulkAuditEvent = JSON.parse(message.data)
    if (event.type === 'started') {
      handlers.onStarted?.(event.portsTotal)
    } else if (event.type === 'progress') {
      handlers.onProgress?.(event.portsDone, event.portsTotal)
    } else if (event.type === 'port_open') {
      handlers.onPortOpen?.(event.ip, event.port, event.deviceName)
    } else if (event.type === 'done') {
      handlers.onDone?.(event.result)
      source.close()
    } else if (event.type === 'stopped') {
      handlers.onStopped?.(event.message)
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message)
      source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the audit stream.')
    source.close()
  }

  return () => source.close()
}
