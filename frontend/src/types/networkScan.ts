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
  ports?: PortCheckResult[]
}

export type NetworkScanResult = {
  targets: string
  hostsScanned: number
  aliveCount: number
  results: NetworkHostResult[]
}
