export type AuditDevice = {
  device_name: string
  customer_name: string
  dealer_name: string
  ip_addresses: string[]
}

export type PortMode = 'common' | 'full' | 'custom'
export type ScanOrigin = 'local' | 'ssh'
export type SSHAuthMode = 'password' | 'key'

export type BulkPortAuditRequest = {
  devices: AuditDevice[]
  portMode: PortMode
  customPorts?: string
  batchSize?: number
  origin: ScanOrigin
  sshHost?: string
  sshPort?: number
  sshUsername?: string
  sshAuthMode?: SSHAuthMode
  sshPassword?: string
  sshPrivateKey?: string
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
}

export type BulkPortAuditResult = {
  targets: AuditTargetResult[]
  portsScanned: number
}

export type BulkAuditEvent =
  | { type: 'started'; portsTotal?: number }
  | { type: 'progress'; portsDone: number; portsTotal: number }
  | { type: 'port_open'; ip: string; port: number; deviceName: string }
  | { type: 'done'; result: BulkPortAuditResult }
  | { type: 'stopped'; message?: string }
  | { type: 'error'; code: string; message: string }
