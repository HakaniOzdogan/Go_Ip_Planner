import type { PacketInfo } from './packetCapture'

export type PacketProtocol = 'tcp' | 'udp'

export type TcpFlag = 'SYN' | 'ACK' | 'FIN' | 'RST' | 'PSH' | 'URG'

export type PacketSendRequest = {
  interface: string
  protocol: PacketProtocol
  dstIp: string
  dstPort: number
  srcPort?: number
  flags?: TcpFlag[]
  seq?: number
  ack?: number
  payload?: string
}

export type SendEvent =
  | { type: 'sent'; packet: PacketInfo }
  | { type: 'reply'; packet: PacketInfo }
  | { type: 'timeout'; message?: string }
  | { type: 'done' }
  | { type: 'error'; code: string; message: string }
