export type WhoisContact = {
  name?: string
  organization?: string
  street?: string
  city?: string
  state?: string
  postalCode?: string
  country?: string
  phone?: string
  fax?: string
  email?: string
}

export type WhoisRequest = {
  domain: string
}

export type WhoisResult = {
  domain: string
  queriedServers: string[]
  registrar?: string
  registrarUrl?: string
  registrarIanaId?: string
  registrarAbuseEmail?: string
  registrarAbusePhone?: string
  creationDate?: string
  updatedDate?: string
  expiryDate?: string
  registrant: WhoisContact
  admin: WhoisContact
  tech: WhoisContact
  nameServers?: string[]
  ttl?: string
  statuses?: string[]
  dnssec?: string
  raw: string
}
