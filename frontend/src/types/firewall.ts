export type FirewallRuleRequest = {
  port: number
}

export type FirewallRuleStatus = {
  port: number
  ruleName: string
  open: boolean
  success: boolean
  detail?: string
}
