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
import type { TFunction } from 'i18next'
import { z } from 'zod'

import { isSafeExternalHttpUrl } from '../constants'
import type { AcePayAdminConfig, AcePayChainCode } from '../types'

export type AcePayChainFieldMap = {
  chain: AcePayChainCode
  title: string
  addressPlaceholder: string
  defaultRpcHint: string
  enabledField: 'eth_enabled' | 'bsc_enabled' | 'sol_enabled'
  addressField: 'eth_address' | 'bsc_address' | 'sol_address'
  rpcField: 'eth_rpc_url' | 'bsc_rpc_url' | 'sol_rpc_url'
  rpcConfiguredField:
    | 'eth_rpc_configured'
    | 'bsc_rpc_configured'
    | 'sol_rpc_configured'
  clearRpcField: 'clear_eth_rpc' | 'clear_bsc_rpc' | 'clear_sol_rpc'
  confirmationsField?: 'eth_confirmations' | 'bsc_confirmations'
}

export const ACE_PAY_ADMIN_CHAIN_CONFIGS: readonly AcePayChainFieldMap[] = [
  {
    chain: 'ETH',
    title: 'Ethereum (ERC-20)',
    addressPlaceholder: '0x...',
    defaultRpcHint: 'https://ethereum-rpc.publicnode.com',
    enabledField: 'eth_enabled',
    addressField: 'eth_address',
    rpcField: 'eth_rpc_url',
    rpcConfiguredField: 'eth_rpc_configured',
    clearRpcField: 'clear_eth_rpc',
    confirmationsField: 'eth_confirmations',
  },
  {
    chain: 'BSC',
    title: 'BNB Smart Chain (BEP-20)',
    addressPlaceholder: '0x...',
    defaultRpcHint: 'https://bsc-dataseed.bnbchain.org',
    enabledField: 'bsc_enabled',
    addressField: 'bsc_address',
    rpcField: 'bsc_rpc_url',
    rpcConfiguredField: 'bsc_rpc_configured',
    clearRpcField: 'clear_bsc_rpc',
    confirmationsField: 'bsc_confirmations',
  },
  {
    chain: 'SOL',
    title: 'Solana (SPL)',
    addressPlaceholder: 'Base58 public key...',
    defaultRpcHint: 'https://api.mainnet-beta.solana.com',
    enabledField: 'sol_enabled',
    addressField: 'sol_address',
    rpcField: 'sol_rpc_url',
    rpcConfiguredField: 'sol_rpc_configured',
    clearRpcField: 'clear_sol_rpc',
  },
] as const

const EVM_ADDRESS_REGEX = /^0x[a-fA-F0-9]{40}$/
const SOL_ADDRESS_REGEX = /^[1-9A-HJ-NP-Za-km-z]{32,44}$/

function isPositiveDecimalString(value: string): boolean {
  const trimmed = value.trim()
  if (!/^\d+(\.\d+)?$/.test(trimmed)) return false
  const num = Number(trimmed)
  return Number.isFinite(num) && num > 0
}

export function createAcePayAdminSchema(t: TFunction) {
  const optionalHttpUrl = z
    .string()
    .refine(
      (val) => !val.trim() || isSafeExternalHttpUrl(val),
      t('Please enter a valid http:// or https:// URL')
    )

  return z
    .object({
      enabled: z.boolean(),
      keep_legacy_topup: z.boolean(),
      cny_enabled: z.boolean(),
      cny_exchange_rate: z
        .string()
        .refine(
          isPositiveDecimalString,
          t('Exchange rate must be a positive number')
        ),
      cny_shop_url: optionalHttpUrl,
      cny_tiers: z.array(
        z.object({
          cny_amount: z
            .number({ error: t('Tier amount must be a positive integer') })
            .int(t('Tier amount must be a positive integer'))
            .positive(t('Tier amount must be a positive integer')),
          shop_url: optionalHttpUrl,
        })
      ),
      crypto_enabled: z.boolean(),
      crypto_usd_rate: z
        .string()
        .refine(
          isPositiveDecimalString,
          t('Exchange rate must be a positive number')
        ),
      crypto_credit_tail: z.boolean(),
      crypto_min_amount: z
        .number({ error: t('Minimum amount must be at least 1') })
        .int()
        .min(1, t('Minimum amount must be at least 1')),
      crypto_max_amount: z
        .number({ error: t('Maximum amount must be at least 1') })
        .int()
        .min(1, t('Maximum amount must be at least 1')),
      crypto_presets: z.array(z.number().int().positive()),
      order_expire_seconds: z
        .number({
          error: t('Order expiration must be between 60 and 86400 seconds'),
        })
        .int()
        .min(60, t('Order expiration must be between 60 and 86400 seconds'))
        .max(86400, t('Order expiration must be between 60 and 86400 seconds')),
      eth_enabled: z.boolean(),
      eth_address: z.string(),
      eth_rpc_url: optionalHttpUrl,
      eth_rpc_configured: z.boolean(),
      clear_eth_rpc: z.boolean(),
      eth_confirmations: z.number().int().min(1).max(200),
      bsc_enabled: z.boolean(),
      bsc_address: z.string(),
      bsc_rpc_url: optionalHttpUrl,
      bsc_rpc_configured: z.boolean(),
      clear_bsc_rpc: z.boolean(),
      bsc_confirmations: z.number().int().min(1).max(200),
      sol_enabled: z.boolean(),
      sol_address: z.string(),
      sol_rpc_url: optionalHttpUrl,
      sol_rpc_configured: z.boolean(),
      clear_sol_rpc: z.boolean(),
    })
    .superRefine((values, ctx) => {
      if (values.crypto_max_amount < values.crypto_min_amount) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['crypto_max_amount'],
          message: t(
            'Maximum amount must be greater than or equal to minimum amount'
          ),
        })
      }

      const seenTiers = new Set<number>()
      values.cny_tiers.forEach((tier, index) => {
        if (seenTiers.has(tier.cny_amount)) {
          ctx.addIssue({
            code: z.ZodIssueCode.custom,
            path: ['cny_tiers', index, 'cny_amount'],
            message: t('Duplicate CNY tier amount'),
          })
        }
        seenTiers.add(tier.cny_amount)
      })

      const ethAddr = values.eth_address.trim()
      if (values.eth_enabled && !ethAddr) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['eth_address'],
          message: t('Receiving address is required when Ethereum is enabled'),
        })
      } else if (ethAddr && !EVM_ADDRESS_REGEX.test(ethAddr)) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['eth_address'],
          message: t(
            'Invalid EVM address format (expected 0x followed by 40 hex characters)'
          ),
        })
      }

      const bscAddr = values.bsc_address.trim()
      if (values.bsc_enabled && !bscAddr) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['bsc_address'],
          message: t(
            'Receiving address is required when BNB Smart Chain is enabled'
          ),
        })
      } else if (bscAddr && !EVM_ADDRESS_REGEX.test(bscAddr)) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['bsc_address'],
          message: t(
            'Invalid EVM address format (expected 0x followed by 40 hex characters)'
          ),
        })
      }

      const solAddr = values.sol_address.trim()
      if (values.sol_enabled && !solAddr) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['sol_address'],
          message: t('Receiving address is required when Solana is enabled'),
        })
      } else if (solAddr && !SOL_ADDRESS_REGEX.test(solAddr)) {
        ctx.addIssue({
          code: z.ZodIssueCode.custom,
          path: ['sol_address'],
          message: t('Invalid Solana Base58 wallet address'),
        })
      }
    })
}

export type AcePayAdminFormValues = z.infer<
  ReturnType<typeof createAcePayAdminSchema>
>

export function toAcePayAdminFormValues(
  config: AcePayAdminConfig
): AcePayAdminFormValues {
  return {
    enabled: Boolean(config.enabled),
    keep_legacy_topup: Boolean(config.keep_legacy_topup),
    cny_enabled: Boolean(config.cny_enabled),
    cny_exchange_rate: config.cny_exchange_rate?.trim() || '6.7',
    cny_shop_url: config.cny_shop_url ?? '',
    cny_tiers: Array.isArray(config.cny_tiers)
      ? config.cny_tiers.map((item) => ({
          cny_amount: item.cny_amount,
          shop_url: item.shop_url ?? '',
        }))
      : [],
    crypto_enabled: Boolean(config.crypto_enabled),
    crypto_usd_rate: config.crypto_usd_rate?.trim() || '1',
    crypto_credit_tail: Boolean(config.crypto_credit_tail),
    crypto_min_amount:
      config.crypto_min_amount > 0 ? config.crypto_min_amount : 1,
    crypto_max_amount:
      config.crypto_max_amount > 0 ? config.crypto_max_amount : 10000,
    crypto_presets: Array.isArray(config.crypto_presets)
      ? [...config.crypto_presets]
      : [5, 10, 20, 50, 100, 500],
    order_expire_seconds:
      config.order_expire_seconds >= 60 ? config.order_expire_seconds : 1800,
    eth_enabled: Boolean(config.eth_enabled),
    eth_address: config.eth_address ?? '',
    eth_rpc_url: '',
    eth_rpc_configured: Boolean(config.eth_rpc_configured),
    clear_eth_rpc: false,
    eth_confirmations:
      config.eth_confirmations > 0 ? config.eth_confirmations : 6,
    bsc_enabled: Boolean(config.bsc_enabled),
    bsc_address: config.bsc_address ?? '',
    bsc_rpc_url: '',
    bsc_rpc_configured: Boolean(config.bsc_rpc_configured),
    clear_bsc_rpc: false,
    bsc_confirmations:
      config.bsc_confirmations > 0 ? config.bsc_confirmations : 15,
    sol_enabled: Boolean(config.sol_enabled),
    sol_address: config.sol_address ?? '',
    sol_rpc_url: '',
    sol_rpc_configured: Boolean(config.sol_rpc_configured),
    clear_sol_rpc: false,
  }
}

export function toAcePayAdminSubmitPayload(
  values: AcePayAdminFormValues
): AcePayAdminConfig {
  const ethRpc = values.eth_rpc_url.trim()
  const bscRpc = values.bsc_rpc_url.trim()
  const solRpc = values.sol_rpc_url.trim()

  return {
    enabled: values.enabled,
    keep_legacy_topup: values.keep_legacy_topup,
    cny_enabled: values.cny_enabled,
    cny_exchange_rate: values.cny_exchange_rate.trim(),
    cny_shop_url: values.cny_shop_url.trim(),
    cny_tiers: values.cny_tiers.map((tier) => ({
      cny_amount: tier.cny_amount,
      shop_url: tier.shop_url.trim(),
    })),
    crypto_enabled: values.crypto_enabled,
    crypto_usd_rate: values.crypto_usd_rate.trim(),
    crypto_credit_tail: values.crypto_credit_tail,
    crypto_min_amount: values.crypto_min_amount,
    crypto_max_amount: values.crypto_max_amount,
    crypto_presets: [...values.crypto_presets].sort((a, b) => a - b),
    order_expire_seconds: values.order_expire_seconds,
    eth_enabled: values.eth_enabled,
    eth_address: values.eth_address.trim(),
    eth_rpc_url: values.clear_eth_rpc ? '' : ethRpc,
    eth_rpc_configured: values.eth_rpc_configured,
    clear_eth_rpc: values.clear_eth_rpc && !ethRpc,
    eth_confirmations: values.eth_confirmations,
    bsc_enabled: values.bsc_enabled,
    bsc_address: values.bsc_address.trim(),
    bsc_rpc_url: values.clear_bsc_rpc ? '' : bscRpc,
    bsc_rpc_configured: values.bsc_rpc_configured,
    clear_bsc_rpc: values.clear_bsc_rpc && !bscRpc,
    bsc_confirmations: values.bsc_confirmations,
    sol_enabled: values.sol_enabled,
    sol_address: values.sol_address.trim(),
    sol_rpc_url: values.clear_sol_rpc ? '' : solRpc,
    sol_rpc_configured: values.sol_rpc_configured,
    clear_sol_rpc: values.clear_sol_rpc && !solRpc,
  }
}
