export type PortStatus = 'open' | 'closed' | 'filtered'

export type PortCheckRequest = {
  host: string
  port: number
}

export type PortCheckResult = {
  host: string
  port: number
  status: PortStatus
}

export type PortScanResult = {
  host: string
  results: PortCheckResult[]
}
