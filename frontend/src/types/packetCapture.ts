export type NetworkInterfaceInfo = {
  name: string
  description: string
  addresses?: string[]
  cidr?: string
}

export type PacketCaptureRequest = {
  interface: string
  filter?: string
}

export type PacketInfo = {
  number: number
  timestamp: string
  srcIp?: string
  dstIp?: string
  srcPort?: number
  dstPort?: number
  protocol: string
  length: number
  info: string
  streamId?: number
  rawHex?: string
}

export type CaptureEvent =
  | { type: 'started' }
  | { type: 'packet'; packet: PacketInfo }
  | { type: 'stopped'; message?: string }
  | { type: 'error'; code: string; message: string }

export type InterfaceActivity = {
  interface: string
  packetsPerSecond: number
  live: boolean
  unavailable?: boolean
}

export type ActivityEvent =
  | { type: 'activity'; activities: InterfaceActivity[] }
  | { type: 'stopped'; message?: string }
  | { type: 'error'; code: string; message: string }
