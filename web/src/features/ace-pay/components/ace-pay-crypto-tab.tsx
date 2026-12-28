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
import { AlertCircle, ArrowRight, Check, Clock, Loader2 } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import {
  ACE_PAY_DEFAULT_CRYPTO_PRESETS,
  ACE_PAY_DEFAULT_CRYPTO_USD_RATE,
  ACE_PAY_SUPPORTED_CHAINS,
  ACE_PAY_TOKENS,
} from '../constants'
import type {
  AcePayChainCode,
  AcePayCryptoInfo,
  AcePayCryptoOrder,
  AcePayTokenSymbol,
} from '../types'
import { AcePayChainIcon, AcePayTokenIcon } from './ace-pay-icons'

interface AcePayCryptoTabProps {
  crypto: AcePayCryptoInfo
  selectedToken: AcePayTokenSymbol
  onSelectToken: (token: AcePayTokenSymbol) => void
  selectedChain: AcePayChainCode | null
  onSelectChain: (chain: AcePayChainCode) => void
  amountInput: string
  onAmountInputChange: (value: string) => void
  activeOrder: AcePayCryptoOrder | null
  onReopenActiveOrder: () => void
  onSubmitOrder: () => void
  submitting: boolean
}

function parsePositiveIntegerAmount(raw: string): number | null {
  const trimmed = raw.trim()
  if (!/^\d+$/.test(trimmed)) return null
  const parsed = Number.parseInt(trimmed, 10)
  if (!Number.isSafeInteger(parsed) || parsed <= 0) return null
  return parsed
}

export function AcePayCryptoTab(props: AcePayCryptoTabProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  const usdRateStr =
    props.crypto.usd_rate?.trim() || ACE_PAY_DEFAULT_CRYPTO_USD_RATE
  const usdRateNum = useMemo(() => {
    const parsed = Number.parseFloat(usdRateStr)
    return Number.isFinite(parsed) && parsed > 0 ? parsed : 1
  }, [usdRateStr])

  const minAmount = props.crypto.min_amount > 0 ? props.crypto.min_amount : 1
  const maxAmount =
    props.crypto.max_amount >= minAmount ? props.crypto.max_amount : 10000
  const presets =
    Array.isArray(props.crypto.presets) && props.crypto.presets.length > 0
      ? props.crypto.presets
      : ACE_PAY_DEFAULT_CRYPTO_PRESETS

  const enabledTokens = useMemo(() => {
    if (Array.isArray(props.crypto.tokens) && props.crypto.tokens.length > 0) {
      return new Set(props.crypto.tokens)
    }
    return new Set(ACE_PAY_TOKENS)
  }, [props.crypto.tokens])

  const chainAvailability = useMemo(() => {
    const map = new Map<
      AcePayChainCode,
      { enabled: boolean; name: string; confirmations: number }
    >()
    for (const supported of ACE_PAY_SUPPORTED_CHAINS) {
      const match = props.crypto.chains?.find(
        (item) => item.chain === supported.chain
      )
      const supportsToken =
        match != null &&
        match.enabled !== false &&
        (!Array.isArray(match.tokens) ||
          match.tokens.length === 0 ||
          match.tokens.includes(props.selectedToken))
      map.set(supported.chain, {
        enabled: supportsToken,
        name: match?.name?.trim() || supported.name,
        confirmations: match?.confirmations ?? 0,
      })
    }
    return map
  }, [props.crypto.chains, props.selectedToken])

  const parsedAmount = parsePositiveIntegerAmount(props.amountInput)
  const isOutOfRange =
    parsedAmount !== null &&
    (parsedAmount < minAmount || parsedAmount > maxAmount)
  const isInvalidFormat =
    props.amountInput.trim() !== '' && parsedAmount === null

  const selectedChainMeta = props.selectedChain
    ? chainAvailability.get(props.selectedChain)
    : undefined
  const isSelectedChainValid = Boolean(
    props.selectedChain && selectedChainMeta?.enabled
  )

  const estimatedUsdFormatted = useMemo(() => {
    if (parsedAmount === null) return '0.0000'
    return (parsedAmount * usdRateNum).toFixed(4)
  }, [parsedAmount, usdRateNum])

  const canSubmit =
    !props.submitting &&
    props.activeOrder?.status !== 'pending' &&
    isSelectedChainValid &&
    parsedAmount !== null &&
    !isOutOfRange

  const rateDisplayUsd = Number.isFinite(Number(usdRateStr))
    ? Number(usdRateStr).toFixed(2).replace(/\.00$/, '')
    : usdRateStr

  return (
    <div className='space-y-4'>
      {props.activeOrder && props.activeOrder.status === 'pending' ? (
        <div className='flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-500/40 bg-amber-500/10 px-4 py-3'>
          <div className='flex items-center gap-2.5 text-xs sm:text-sm'>
            <Clock
              className='size-4 shrink-0 text-amber-600 dark:text-amber-400'
              aria-hidden='true'
            />
            <span>
              {t(
                'Pending order {{tradeNo}}: {{amount}} {{token}} awaiting transfer',
                {
                  tradeNo: props.activeOrder.trade_no,
                  amount: props.activeOrder.pay_amount,
                  token: props.activeOrder.token,
                }
              )}
            </span>
          </div>
          <Button
            type='button'
            size='sm'
            variant='outline'
            onClick={props.onReopenActiveOrder}
          >
            {t('Resume Payment')}
          </Button>
        </div>
      ) : null}

      <div className='flex flex-wrap items-center justify-between gap-2.5'>
        <h3 className='text-base font-semibold sm:text-lg'>
          {t('Crypto Recharge')}
        </h3>
        <span
          data-testid='ace-pay-crypto-rate-badge'
          className='border-primary/40 bg-primary/12 text-primary dark:border-primary/55 dark:bg-primary/20 inline-flex items-center gap-1.5 rounded-full border px-3.5 py-1 font-mono text-sm font-bold tabular-nums shadow-xs dark:text-[color-mix(in_oklch,var(--primary)_68%,var(--foreground))]'
        >
          1 {props.selectedToken} = ${rateDisplayUsd}
        </span>
      </div>

      <div className='bg-card overflow-hidden rounded-xl border'>
        <div className='grid divide-y lg:grid-cols-[minmax(0,1fr)_310px] lg:divide-x lg:divide-y-0'>
          {/* Left Column: 3 Steps */}
          <div className='space-y-6 p-4 sm:p-6'>
            {/* Step 01: Payment Token */}
            <div className='space-y-3'>
              <div className='text-muted-foreground flex items-center gap-2 text-xs font-medium'>
                <span className='font-mono'>01</span>
                <span className='text-foreground'>{t('Payment Token')}</span>
              </div>
              <div className='grid grid-cols-2 gap-3'>
                {ACE_PAY_TOKENS.map((token) => {
                  const isTokenEnabled = enabledTokens.has(token)
                  const isSelected = props.selectedToken === token
                  return (
                    <button
                      key={token}
                      type='button'
                      disabled={!isTokenEnabled}
                      aria-pressed={isSelected}
                      onClick={() => props.onSelectToken(token)}
                      className={cn(
                        'flex h-14 items-center justify-between rounded-xl border px-4 text-left transition-all outline-none focus-visible:ring-2 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50',
                        isSelected
                          ? 'border-primary bg-primary/10 shadow-xs'
                          : 'border-border bg-background/60 hover:border-foreground/30 hover:bg-muted/40'
                      )}
                    >
                      <span className='flex items-center gap-3'>
                        <AcePayTokenIcon token={token} className='size-6' />
                        <span className='text-sm font-semibold'>{token}</span>
                      </span>
                      <span
                        className={cn(
                          'flex size-5 items-center justify-center rounded-full border transition-colors',
                          isSelected
                            ? 'border-primary bg-primary text-primary-foreground'
                            : 'border-muted-foreground/30'
                        )}
                        aria-hidden='true'
                      >
                        {isSelected ? (
                          <Check className='size-3 stroke-[3]' />
                        ) : null}
                      </span>
                    </button>
                  )
                })}
              </div>
            </div>

            {/* Step 02: Transfer Network (Strictly ETH / BSC / Solana) */}
            <div className='space-y-3 border-t pt-5'>
              <div className='text-muted-foreground flex items-center gap-2 text-xs font-medium'>
                <span className='font-mono'>02</span>
                <span className='text-foreground'>{t('Transfer Network')}</span>
              </div>
              <div className='grid gap-3 sm:grid-cols-3'>
                {ACE_PAY_SUPPORTED_CHAINS.map((chainDef) => {
                  const meta = chainAvailability.get(chainDef.chain)
                  const isEnabled = Boolean(meta?.enabled)
                  const isSelected =
                    isEnabled && props.selectedChain === chainDef.chain
                  return (
                    <button
                      key={chainDef.chain}
                      type='button'
                      disabled={!isEnabled}
                      aria-pressed={isSelected}
                      onClick={() => props.onSelectChain(chainDef.chain)}
                      className={cn(
                        'relative flex min-h-14 items-center justify-between gap-2.5 rounded-xl border px-3.5 py-2.5 text-left transition-all outline-none focus-visible:ring-2 focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50',
                        isSelected
                          ? 'border-primary bg-primary/10 shadow-xs'
                          : 'border-border bg-background/60 hover:border-foreground/30 hover:bg-muted/40'
                      )}
                    >
                      <span className='flex min-w-0 items-center gap-2.5'>
                        <AcePayChainIcon
                          chain={chainDef.chain}
                          className='size-6'
                        />
                        <span className='min-w-0'>
                          <span className='block truncate text-sm font-semibold'>
                            {meta?.name ?? chainDef.name}
                          </span>
                          <span className='text-muted-foreground block text-[11px]'>
                            {isEnabled ? chainDef.shortLabel : t('Unavailable')}
                          </span>
                        </span>
                      </span>
                      {isSelected ? (
                        <span
                          className='bg-primary/20 text-primary flex size-4 shrink-0 items-center justify-center rounded-full'
                          aria-hidden='true'
                        >
                          <Check className='size-2.5 stroke-[3]' />
                        </span>
                      ) : null}
                    </button>
                  )
                })}
              </div>
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Must match the network selected on your withdrawal platform'
                )}
              </p>
            </div>

            {/* Step 03: Payment Amount */}
            <div className='space-y-3 border-t pt-5'>
              <div className='text-muted-foreground flex items-center gap-2 text-xs font-medium'>
                <span className='font-mono'>03</span>
                <Label
                  htmlFor='ace-pay-crypto-amount'
                  className='text-foreground text-xs font-medium'
                >
                  {t('Payment Amount')}
                </Label>
              </div>

              <div className='relative'>
                <Input
                  id='ace-pay-crypto-amount'
                  type='text'
                  inputMode='numeric'
                  value={props.amountInput}
                  aria-invalid={isOutOfRange || isInvalidFormat}
                  onChange={(event) =>
                    props.onAmountInputChange(event.target.value)
                  }
                  placeholder={String(minAmount)}
                  className='h-12 pr-16 font-mono text-lg font-semibold tabular-nums'
                />
                <span className='text-muted-foreground pointer-events-none absolute top-1/2 right-4 -translate-y-1/2 text-xs font-semibold'>
                  {props.selectedToken}
                </span>
              </div>

              <div className='flex flex-wrap items-center justify-between gap-2'>
                <div className='flex flex-wrap items-center gap-1.5'>
                  {presets.map((preset) => {
                    const isPresetSelected = parsedAmount === preset
                    return (
                      <Button
                        key={preset}
                        type='button'
                        size='xs'
                        variant={isPresetSelected ? 'default' : 'outline'}
                        onClick={() =>
                          props.onAmountInputChange(String(preset))
                        }
                        className='font-mono tabular-nums'
                      >
                        {formatNumber(preset, locale)}
                      </Button>
                    )
                  })}
                </div>
                <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                  {formatNumber(minAmount, locale)}–
                  {formatNumber(maxAmount, locale)} {props.selectedToken}
                </span>
              </div>

              {isInvalidFormat ? (
                <p role='alert' className='text-destructive text-xs'>
                  {t('Please enter a whole number amount')}
                </p>
              ) : null}
              {isOutOfRange ? (
                <p role='alert' className='text-destructive text-xs'>
                  {t('Amount must be between {{min}} and {{max}} {{token}}', {
                    min: formatNumber(minAmount, locale),
                    max: formatNumber(maxAmount, locale),
                    token: props.selectedToken,
                  })}
                </p>
              ) : null}
            </div>
          </div>

          {/* Right Column: Settlement Summary */}
          <div className='bg-muted/15 flex flex-col justify-between p-4 sm:p-6'>
            <div className='space-y-5'>
              <div className='space-y-1.5'>
                <div className='text-muted-foreground text-xs'>
                  {t('Estimated Credit Balance')}
                </div>
                <div
                  className='text-foreground font-mono text-3xl font-bold tracking-tight tabular-nums'
                  data-testid='ace-pay-estimated-balance'
                >
                  ${estimatedUsdFormatted}
                </div>
                <div className='text-muted-foreground text-[11px]'>
                  {t(
                    'Final amount with identification tail will be shown in the next step'
                  )}
                </div>
              </div>

              <div className='space-y-2.5 border-y py-4 text-xs'>
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-muted-foreground'>
                    {t('Payment Token')}
                  </span>
                  <span className='font-semibold'>{props.selectedToken}</span>
                </div>
                <div className='flex items-center justify-between gap-2'>
                  <span className='text-muted-foreground'>
                    {t('Transfer Network')}
                  </span>
                  {isSelectedChainValid && selectedChainMeta ? (
                    <span className='font-semibold'>
                      {selectedChainMeta.name}
                    </span>
                  ) : (
                    <Badge variant='outline'>{t('Not selected')}</Badge>
                  )}
                </div>
              </div>

              <div className='space-y-2.5 rounded-lg border border-amber-500/30 bg-amber-500/5 p-3 text-xs leading-relaxed text-amber-700 dark:text-amber-300'>
                <div className='flex items-start gap-2'>
                  <AlertCircle
                    className='mt-0.5 size-3.5 shrink-0'
                    aria-hidden='true'
                  />
                  <p>
                    {t(
                      'Exchange withdrawals incur network fees. Please verify the exact amount received after fee deduction.'
                    )}
                  </p>
                </div>
                <p className='pl-5.5 font-medium'>
                  {t(
                    'Orders include a 4-decimal identification tail. Do not round the amount.'
                  )}
                </p>
              </div>
            </div>

            <div className='mt-6'>
              <Button
                type='button'
                size='lg'
                disabled={!canSubmit}
                onClick={props.onSubmitOrder}
                className='h-11 w-full justify-between px-4 font-semibold'
              >
                <span>{t('View Payment Info')}</span>
                {props.submitting ? (
                  <Loader2 className='size-4 animate-spin' />
                ) : (
                  <ArrowRight className='size-4' aria-hidden='true' />
                )}
              </Button>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
