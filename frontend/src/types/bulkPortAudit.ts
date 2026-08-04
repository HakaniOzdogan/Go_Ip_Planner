export type AuditDevice = {
  device_name: string
  customer_name: string
  dealer_name: string
  ip_addresses: string[]
}

export type PortMode = 'common' | 'full' | 'custom'
export type ScanOrigin = 'local' | 'ssh' | 'hybrid' | 'dual'
export type SSHAuthMode = 'password' | 'key'

export type BulkPortAuditRequest = {
  devices: AuditDevice[]
  portMode: PortMode
  customPorts?: string
  /** Ports per second each individual target is probed at (not overall throughput). */
  targetRateLimit?: number
  /** How long (ms) a filtered/silent port is waited on before being counted as not-open, for targets auto-detected as domestic (Turkey). Unset falls back to 300ms. */
  dialTimeoutDomesticMs?: number
  /** Same, for targets auto-detected as international. Unset falls back to 800ms. */
  dialTimeoutInternationalMs?: number
  /** Total connection attempts allowed in flight across the whole job (every target combined). Unset falls back to an auto-computed value. */
  maxConcurrentDials?: number
  /** Extra attempts a filtered/ambiguous port gets before being accepted as final. Open/closed results are never retried. Unset falls back to 0 (no retries). */
  portRetries?: number
  origin: ScanOrigin
  sshHost?: string
  sshPort?: number
  sshUsername?: string
  sshAuthMode?: SSHAuthMode
  sshPassword?: string
  sshPrivateKey?: string
  /** Picks a saved connection (see SSHProfileSummary) instead of the raw ssh* fields above — the backend resolves it (including the stored secret) server-side. */
  sshProfileId?: string
}

export type SSHProfileSummary = {
  id: string
  name: string
  host: string
  port: number
  username: string
  authMode: SSHAuthMode
  createdAt: string
}

export type SaveSSHProfileRequest = {
  name: string
  host: string
  port: number
  username: string
  authMode: SSHAuthMode
  password?: string
  privateKey?: string
}

export type CreateJobResponse = {
  jobId: string
  targetCount: number
  portsTotal: number
}

export type AuditTargetResult = {
  ip: string
  deviceName: string
  customerName: string
  dealerName: string
  openPorts: number[]
  isDomestic: boolean
  /** Only present for "dual" origin runs — see openPortsRemote. */
  openPortsLocal?: number[]
  /** Only present for "dual" origin runs, where every target is scanned from both the local machine and the SSH server at once — lets the report show what each side actually found, instead of just their union in openPorts. */
  openPortsRemote?: number[]
}

export type BulkPortAuditResult = {
  targets: AuditTargetResult[]
  portsScanned: number
}

export type BulkAuditEvent =
  | { type: 'started'; portsTotal?: number }
  | { type: 'progress'; portsDone: number; portsTotal: number; source?: 'local' | 'remote' }
  | { type: 'port_open'; ip: string; port: number; deviceName: string; source?: 'local' | 'remote' }
  | { type: 'throughput'; bytesPerSec: number; source?: 'local' | 'remote' }
  | { type: 'done'; result: BulkPortAuditResult }
  | { type: 'stopped'; message?: string }
  /** source present = one half of a hybrid/dual run failed — non-fatal, the job keeps going; source absent = the whole job failed. */
  | { type: 'error'; code: string; message: string; source?: 'local' | 'remote' }

export type CalibrationTargetResult = {
  ip: string
  deviceName: string
  isDomestic: boolean
  recommendedDialTimeoutMs: number
  timeoutCalibrated: boolean
  recommendedRatePerSecond: number
  sampleOpenPorts: number[]
  /** "local" or "remote" — under "dual" origin the same IP produces one result per path. */
  source: 'local' | 'remote'
}

export type CalibrationSummary = {
  targets: CalibrationTargetResult[]
  recommendedDialTimeoutDomesticMs: number
  recommendedDialTimeoutInternationalMs: number
  recommendedTargetRateLimit: number
}

export type CalibrationEvent =
  | { type: 'started'; targetCount: number }
  | {
      type: 'target_progress'
      targetIndex: number
      targetCount: number
      ip: string
      source: 'local' | 'remote'
      phase: 'rtt' | 'ramp' | 'refine'
      step: number
      rate: number
      degraded: boolean
    }
  | { type: 'target_result'; targetIndex: number; targetCount: number; ip: string; source: 'local' | 'remote'; result: CalibrationTargetResult }
  | { type: 'done'; summary: CalibrationSummary }
  | { type: 'stopped' }
  | { type: 'error'; code: string; message: string }
