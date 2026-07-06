import type { PortCheckResult } from './portCheck'

export type NetworkScanRequest = {
  cidr: string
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
  network: string
  hostsScanned: number
  aliveCount: number
  results: NetworkHostResult[]
}
