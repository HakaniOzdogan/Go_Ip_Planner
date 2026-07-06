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
  | { type: 'done'; result: NetworkScanResult }
  | { type: 'error'; code: string; message: string }
