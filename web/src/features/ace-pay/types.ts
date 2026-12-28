/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
export type AcePayChainCode = 'ETH' | 'BSC' | 'SOL'
export type AcePayTokenSymbol = 'USDC' | 'USDT'
export type AcePayOrderStatus =
  | 'pending'
  | 'success'
  | 'expired'
  | 'manual'
  | 'cancelled'

export interface AcePayApiResponse<T = unknown> {
  success: boolean
  message?: string
  message_key?: string
  message_params?: Record<string, unknown>
  data?: T
}

export interface AcePayPageInfo<T> {
  page: number
  page_size: number
  total: number
  items: T[]
}

export interface AcePayCnyTierInfo {
  cny_amount: number
  estimated_usd: string | number
  estimated_quota: number
  target_url: string
}

export interface AcePayCnyInfo {
  enabled: boolean
  exchange_rate: string
  shop_url: string
  enable_redemption: boolean
  tiers: AcePayCnyTierInfo[]
}

export interface AcePayChainInfo {
  chain: AcePayChainCode
  name: string
  tokens: AcePayTokenSymbol[]
  confirmations: number
  enabled?: boolean
}

export interface AcePayCryptoInfo {
  enabled: boolean
  usd_rate: string
  credit_tail: boolean
  min_amount: number
  max_amount: number
  presets: number[]
  order_expire_seconds: number
  tokens: AcePayTokenSymbol[]
  chains: AcePayChainInfo[]
}

export interface AcePayInfo {
  enabled: boolean
  keep_legacy_topup: boolean
  compliance_confirmed: boolean
  quota_per_unit: number
  cny: AcePayCnyInfo
  crypto: AcePayCryptoInfo
}

export interface CreateAcePayCryptoOrderRequest {
  token: AcePayTokenSymbol
  chain: AcePayChainCode
  amount: string
}

export interface AcePayCryptoOrder {
  id?: number
  user_id?: number
  username?: string
  trade_no: string
  status: AcePayOrderStatus
  token: AcePayTokenSymbol
  chain: AcePayChainCode
  chain_name?: string
  token_contract?: string
  to_address: string
  qr_content?: string
  base_amount: string
  tail_suffix?: string
  pay_amount: string
  exchange_rate: string
  estimated_usd: string
  credit_quota: number
  tx_hash?: string
  note?: string
  created_at: number
  expires_at: number
  completed_at?: number
  server_now?: number
}

export interface AcePayOrdersQuery {
  p?: number
  page_size?: number
  status?: string
}

export interface AcePayAdminOrdersQuery extends AcePayOrdersQuery {
  keyword?: string
  chain?: string
}

export interface AcePayAdminCnyTier {
  cny_amount: number
  shop_url: string
}

export interface AcePayAdminConfig {
  enabled: boolean
  keep_legacy_topup: boolean
  compliance_confirmed?: boolean
  cny_enabled: boolean
  cny_exchange_rate: string
  cny_shop_url: string
  cny_tiers: AcePayAdminCnyTier[]
  crypto_enabled: boolean
  crypto_usd_rate: string
  crypto_credit_tail: boolean
  crypto_min_amount: number
  crypto_max_amount: number
  crypto_presets: number[]
  order_expire_seconds: number
  eth_enabled: boolean
  eth_address: string
  eth_rpc_url: string
  eth_rpc_configured: boolean
  clear_eth_rpc?: boolean
  eth_confirmations: number
  bsc_enabled: boolean
  bsc_address: string
  bsc_rpc_url: string
  bsc_rpc_configured: boolean
  clear_bsc_rpc?: boolean
  bsc_confirmations: number
  sol_enabled: boolean
  sol_address: string
  sol_rpc_url: string
  sol_rpc_configured: boolean
  clear_sol_rpc?: boolean
}

export interface AcePayManualCompleteRequest {
  tx_hash?: string
  note?: string
}

export interface AcePayBatchRedemptionRequest {
  cny_amount: number
  count: number
  exchange_rate?: string
  name?: string
}

export interface AcePayBatchRedemptionResult {
  name: string
  cny_amount: number
  exchange_rate: string
  estimated_usd: string
  quota: number
  count: number
  keys: string[]
}
