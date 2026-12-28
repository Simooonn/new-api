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
import type { StatusVariant } from '@/components/status-badge'

import type {
  AcePayAdminConfig,
  AcePayChainCode,
  AcePayOrderStatus,
  AcePayTokenSymbol,
} from './types'

export const ACE_PAY_QUERY_KEYS = {
  all: ['ace-pay'] as const,
  info: () => ['ace-pay', 'info'] as const,
  orders: (params?: Record<string, unknown>) =>
    params
      ? (['ace-pay', 'orders', params] as const)
      : (['ace-pay', 'orders'] as const),
  orderDetail: (tradeNo: string) => ['ace-pay', 'order', tradeNo] as const,
  adminConfig: () => ['ace-pay', 'admin-config'] as const,
  adminOrders: (params?: Record<string, unknown>) =>
    params
      ? (['ace-pay', 'admin-orders', params] as const)
      : (['ace-pay', 'admin-orders'] as const),
} as const

export const ACE_PAY_TOKENS: readonly AcePayTokenSymbol[] = ['USDC', 'USDT']

export const ACE_PAY_SUPPORTED_CHAINS: readonly {
  chain: AcePayChainCode
  name: string
  shortLabel: string
}[] = [
  {
    chain: 'ETH',
    name: 'Ethereum',
    shortLabel: 'ERC-20',
  },
  {
    chain: 'BSC',
    name: 'BNB Smart Chain',
    shortLabel: 'BEP-20',
  },
  {
    chain: 'SOL',
    name: 'Solana',
    shortLabel: 'SPL',
  },
] as const

export const ACE_PAY_DEFAULT_CNY_RATE = '6.7'
export const ACE_PAY_DEFAULT_CRYPTO_USD_RATE = '1'
export const ACE_PAY_DEFAULT_CRYPTO_PRESETS = [5, 10, 20, 50, 100, 500]
export const ACE_PAY_DEFAULT_CNY_TIERS = [10, 50, 100, 200, 1000, 2000]
export const ACE_PAY_POLL_INTERVAL_MS = 5000

export const ACE_PAY_ORDER_STATUS_CONFIG: Record<
  AcePayOrderStatus,
  {
    labelKey: string
    variant: StatusVariant
  }
> = {
  pending: {
    labelKey: 'Pending Payment',
    variant: 'warning',
  },
  success: {
    labelKey: 'Completed',
    variant: 'success',
  },
  manual: {
    labelKey: 'Manually Completed',
    variant: 'success',
  },
  expired: {
    labelKey: 'Expired',
    variant: 'danger',
  },
  cancelled: {
    labelKey: 'Cancelled',
    variant: 'neutral',
  },
}

export const DEFAULT_ACE_PAY_ADMIN_CONFIG: AcePayAdminConfig = {
  enabled: false,
  keep_legacy_topup: false,
  cny_enabled: true,
  cny_exchange_rate: ACE_PAY_DEFAULT_CNY_RATE,
  cny_shop_url: '',
  cny_tiers: ACE_PAY_DEFAULT_CNY_TIERS.map((amount) => ({
    cny_amount: amount,
    shop_url: '',
  })),
  crypto_enabled: true,
  crypto_usd_rate: ACE_PAY_DEFAULT_CRYPTO_USD_RATE,
  crypto_credit_tail: true,
  crypto_min_amount: 1,
  crypto_max_amount: 10000,
  crypto_presets: [...ACE_PAY_DEFAULT_CRYPTO_PRESETS],
  order_expire_seconds: 1800,
  eth_enabled: false,
  eth_address: '',
  eth_rpc_url: '',
  eth_rpc_configured: false,
  eth_confirmations: 6,
  bsc_enabled: false,
  bsc_address: '',
  bsc_rpc_url: '',
  bsc_rpc_configured: false,
  bsc_confirmations: 15,
  sol_enabled: false,
  sol_address: '',
  sol_rpc_url: '',
  sol_rpc_configured: false,
}

export function getAcePayChainDisplayName(
  chain: string,
  fallback?: string
): string {
  if (fallback && fallback.trim()) {
    return fallback
  }
  const found = ACE_PAY_SUPPORTED_CHAINS.find((item) => item.chain === chain)
  return found ? found.name : chain
}

export function getAcePayOrderStatusMeta(status: string): {
  labelKey: string
  variant: StatusVariant
} {
  if (status === 'canceled') {
    return ACE_PAY_ORDER_STATUS_CONFIG.cancelled
  }
  if (Object.hasOwn(ACE_PAY_ORDER_STATUS_CONFIG, status)) {
    return ACE_PAY_ORDER_STATUS_CONFIG[status as AcePayOrderStatus]
  }
  return {
    labelKey: 'Pending Payment',
    variant: 'warning',
  }
}

export function isSafeExternalHttpUrl(rawUrl?: string | null): boolean {
  if (!rawUrl) return false
  const trimmed = rawUrl.trim()
  if (!trimmed) return false
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}
