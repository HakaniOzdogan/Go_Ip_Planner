export type BinaryView = {
  full: string
  octets: string[]
  prefixBits: number
  networkPart: string
  hostPart: string
}

export type IPLine = {
  value: string
  binary: BinaryView
}

export type MaskLine = IPLine & {
  prefix: number
}

export type NetworkLine = IPLine & {
  cidr: string
}

export type SubnetResult = {
  network: string
  broadcast: string
  hostMin: string
  hostMax: string
  hostsPerNet: number
}

export type SubnetSummary = {
  mode: string
  subnetCount: number
  totalUsableHosts: number
  limit: number
  truncated: boolean
}

export type CalculationResult = {
  address: IPLine
  netmask: MaskLine
  wildcard: IPLine
  network: NetworkLine
  broadcast: IPLine
  hostMin: IPLine
  hostMax: IPLine
  hostsPerNet: number
  className: string
  isPrivate: boolean
  subnets: SubnetResult[] | null
  subnetSummary: SubnetSummary
}

export type CalculateRequest = {
  address: string
  mask: string
  secondaryMask?: string
  saveHistory?: boolean
}

export type CalculationResponse = {
  id?: string
  input: {
    address: string
    mask: string
    secondaryMask?: string
  }
  result: CalculationResult
  createdAt?: string
}

export type HistoryItem = {
  id: string
  address: string
  mask: string
  secondaryMask?: string
  network: string
  isFavorite: boolean
  createdAt: string
}

export type HistoryListResponse = {
  items: HistoryItem[]
  pagination: {
    limit: number
    offset: number
    total: number
  }
}

export type HostSuggestion = {
  requiredHosts: number
  suggestedPrefix: number
  suggestedMask: string
  usableHosts: number
  wastedHosts: number
  fitsBaseNetwork: boolean
}

export type ComparePlanInput = {
  label: string
  address: string
  mask: string
  secondaryMask: string
}

export type ComparePlansResponse = {
  plans: Array<{
    label: string
    subnetCount: number
    hostsPerSubnet: number
    totalUsableHosts: number
    network: string
  }>
  summary: {
    highestSubnetCount: string
    highestHostsPerSubnet: string
    highestTotalUsableHost: string
  }
}

export type ApiError = {
  code: string
  message: string
  details?: Record<string, unknown>
}
