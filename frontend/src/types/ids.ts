export type IDSSeverity = 'low' | 'medium' | 'high'
export type IDSCategory = 'port_scan' | 'syn_flood' | 'icmp_flood' | 'arp_spoof'

export type IDSAlert = {
  id: string
  timestamp: string
  severity: IDSSeverity
  category: IDSCategory
  sourceIp?: string
  targetIp?: string
  detail: string
}

export type IDSStats = {
  packetsAnalyzed: number
  alertsRaised: number
}

export type IDSEvent =
  | { type: 'started' }
  | { type: 'alert'; alert: IDSAlert }
  | { type: 'stats'; stats: IDSStats }
  | { type: 'stopped'; message?: string }
  | { type: 'error'; code: string; message: string }
