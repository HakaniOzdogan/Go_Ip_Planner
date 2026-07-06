import type { PortCheckResult } from './portCheck'

export type NetworkScanRequest = {
  targets: string
  ports?: number[]
}

export type NetworkHostResult = {
  host: string
  alive: boolean
  hostname?: string
  responseTimeMs?: number
  mac?: string
  vendor?: string
  deviceType?: string
  ports?: PortCheckResult[]
}

export type NetworkScanResult = {
  targets: string
  hostsScanned: number
  aliveCount: number
  results: NetworkHostResult[]
}

export type ScanEvent =
  | { type: 'host'; host: NetworkHostResult; scanned: number; total: number; alive: number }
  // Corrects a host already reported as dead — its MAC resolved via ARP just
  // after the original probe gave up. Replace the existing row, don't append.
  | { type: 'update'; host: NetworkHostResult; scanned: number; total: number; alive: number }
  | { type: 'done'; result: NetworkScanResult }
  | { type: 'error'; code: string; message: string }
