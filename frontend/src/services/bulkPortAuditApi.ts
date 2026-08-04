import type { ApiError } from '../types/ipCalculation'
import type {
  BulkAuditEvent,
  BulkPortAuditRequest,
  CalibrationEvent,
  CreateJobResponse,
  SaveSSHProfileRequest,
  SSHProfileSummary,
} from '../types/bulkPortAudit'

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

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    headers: { 'Content-Type': 'application/json' },
    ...init,
  })
  if (!response.ok) {
    const payload = await response.json().catch(() => null)
    const error: ApiError = payload?.error ?? {
      code: 'REQUEST_FAILED',
      message: `Request failed with status ${response.status}`,
    }
    throw new BulkPortAuditApiError(error)
  }
  if (response.status === 204) return undefined as T
  return response.json()
}

export async function createAuditJob(req: BulkPortAuditRequest): Promise<CreateJobResponse> {
  return requestJSON('/api/v1/bulk-audit/jobs', { method: 'POST', body: JSON.stringify(req) })
}

// testSSHConnection is the "Bağlantıyı Kur" action — connects and
// authenticates only, doesn't start a scan. Same request shape as
// createAuditJob's SSH fields (raw ad-hoc, or sshProfileId).
export async function testSSHConnection(req: Partial<BulkPortAuditRequest>): Promise<void> {
  await requestJSON('/api/v1/bulk-audit/ssh/test', { method: 'POST', body: JSON.stringify(req) })
}

// connectSSH is the persistent version of "Bağlantıyı Kur": the connection
// it opens is kept alive on the backend and reused by scan jobs/calibration
// runs against the same host/port/username, instead of being closed right
// after this request the way testSSHConnection's is. Stays open until
// disconnectSSH is called.
export async function connectSSH(req: Partial<BulkPortAuditRequest>): Promise<void> {
  await requestJSON('/api/v1/bulk-audit/ssh/connect', { method: 'POST', body: JSON.stringify(req) })
}

export async function disconnectSSH(): Promise<void> {
  await requestJSON('/api/v1/bulk-audit/ssh/disconnect', { method: 'POST' })
}

export async function getSSHConnectionStatus(): Promise<{ connected: boolean; key: string }> {
  return requestJSON('/api/v1/bulk-audit/ssh/status')
}

export async function listSSHProfiles(): Promise<SSHProfileSummary[]> {
  const { profiles } = await requestJSON<{ profiles: SSHProfileSummary[] }>('/api/v1/bulk-audit/ssh/profiles')
  return profiles
}

export async function saveSSHProfile(req: SaveSSHProfileRequest): Promise<SSHProfileSummary> {
  return requestJSON('/api/v1/bulk-audit/ssh/profiles', { method: 'POST', body: JSON.stringify(req) })
}

export async function deleteSSHProfile(id: string): Promise<void> {
  await requestJSON(`/api/v1/bulk-audit/ssh/profiles/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

// createCalibrationJob registers a "Sınırları Tespit Et" run — same
// register-via-POST-then-stream-via-GET split as createAuditJob/
// streamAuditJob, for the same reason (the device list can be too large
// for a GET query string). Takes the same request shape as createAuditJob
// (origin + SSH fields included): international targets are now measured
// over the same path — local dial vs. the SSH-connected server — the real
// scan will actually use for them, not always from this process.
export async function createCalibrationJob(req: BulkPortAuditRequest): Promise<{ jobId: string; targetCount: number }> {
  return requestJSON('/api/v1/bulk-audit/calibrate', { method: 'POST', body: JSON.stringify(req) })
}

export type CalibrationStreamHandlers = {
  onStarted?: (targetCount: number) => void
  onTargetProgress?: (
    targetIndex: number,
    targetCount: number,
    ip: string,
    phase: 'rtt' | 'ramp' | 'refine',
    step: number,
    rate: number,
    degraded: boolean,
    source: 'local' | 'remote',
  ) => void
  onTargetResult?: (
    targetIndex: number,
    ip: string,
    result: import('../types/bulkPortAudit').CalibrationTargetResult,
    source: 'local' | 'remote',
  ) => void
  onDone?: (summary: import('../types/bulkPortAudit').CalibrationSummary) => void
  onStopped?: () => void
  onError?: (message: string) => void
}

export function streamCalibrationJob(jobId: string, handlers: CalibrationStreamHandlers): () => void {
  const source = new EventSource(`${API_BASE}/api/v1/bulk-audit/calibrate/${encodeURIComponent(jobId)}/stream`)

  source.onmessage = (message) => {
    const event: CalibrationEvent = JSON.parse(message.data)
    if (event.type === 'started') {
      handlers.onStarted?.(event.targetCount)
    } else if (event.type === 'target_progress') {
      handlers.onTargetProgress?.(event.targetIndex, event.targetCount, event.ip, event.phase, event.step, event.rate, event.degraded, event.source)
    } else if (event.type === 'target_result') {
      handlers.onTargetResult?.(event.targetIndex, event.ip, event.result, event.source)
    } else if (event.type === 'done') {
      handlers.onDone?.(event.summary)
      source.close()
    } else if (event.type === 'stopped') {
      handlers.onStopped?.()
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message)
      source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the calibration stream.')
    source.close()
  }

  return () => source.close()
}

export type AuditStreamHandlers = {
  onStarted?: (portsTotal?: number) => void
  onProgress?: (portsDone: number, portsTotal: number, source?: 'local' | 'remote') => void
  onPortOpen?: (ip: string, port: number, deviceName: string, source?: 'local' | 'remote') => void
  onThroughput?: (bytesPerSec: number, source?: 'local' | 'remote') => void
  onDone?: (result: import('../types/bulkPortAudit').BulkPortAuditResult) => void
  onStopped?: (message?: string) => void
  /** source present = a non-fatal, one-side-only failure (see BulkAuditEvent's "error" variant) — the stream stays open and the job keeps going. */
  onError?: (message: string, source?: 'local' | 'remote') => void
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
      handlers.onProgress?.(event.portsDone, event.portsTotal, event.source)
    } else if (event.type === 'port_open') {
      handlers.onPortOpen?.(event.ip, event.port, event.deviceName, event.source)
    } else if (event.type === 'throughput') {
      handlers.onThroughput?.(event.bytesPerSec, event.source)
    } else if (event.type === 'done') {
      handlers.onDone?.(event.result)
      source.close()
    } else if (event.type === 'stopped') {
      handlers.onStopped?.(event.message)
      source.close()
    } else if (event.type === 'error') {
      handlers.onError?.(event.message, event.source)
      // A source-tagged error is just one half of a hybrid/dual run
      // failing — the job keeps running and will still emit "done", so
      // the stream must stay open for it. Only a source-less error ends
      // the whole run.
      if (!event.source) source.close()
    }
  }

  source.onerror = () => {
    handlers.onError?.('Lost connection to the audit stream.')
    source.close()
  }

  return () => source.close()
}
