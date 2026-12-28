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
import {
  Check,
  ChevronDown,
  CreditCard,
  ExternalLink,
  Gift,
  Loader2,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { IconBadge } from '@/components/ui/icon-badge'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useRedemption } from '@/features/wallet/hooks/use-redemption'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { cn } from '@/lib/utils'

import { ACE_PAY_DEFAULT_CNY_RATE, isSafeExternalHttpUrl } from '../constants'
import type { AcePayCnyInfo, AcePayCnyTierInfo } from '../types'

interface AcePayCnyTabProps {
  cny: AcePayCnyInfo
  selectedCnyAmount: number | null
  onSelectCnyAmount: (amount: number) => void
  redemptionSectionId?: string
  redemptionInputId?: string
  onRedeemSuccess?: () => void
}

function computeFallbackUsd(cnyAmount: number, exchangeRate: string): string {
  const parsedRate = Number.parseFloat(exchangeRate)
  const rate = Number.isFinite(parsedRate) && parsedRate > 0 ? parsedRate : 6.7
  return (cnyAmount / rate).toFixed(2)
}

export function AcePayCnyTab(props: AcePayCnyTabProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { redeeming, redeemCode } = useRedemption()
  const [redemptionCode, setRedemptionCode] = useState('')
  const [aboutOpen, setAboutOpen] = useState(false)

  const tiers = props.cny.tiers ?? []
  const exchangeRate =
    props.cny.exchange_rate?.trim() || ACE_PAY_DEFAULT_CNY_RATE

  const selectedTier: AcePayCnyTierInfo | null = useMemo(() => {
    const list = props.cny.tiers ?? []
    if (list.length === 0) return null
    if (props.selectedCnyAmount != null) {
      const matched = list.find(
        (tier) => tier.cny_amount === props.selectedCnyAmount
      )
      if (matched) return matched
    }
    return list[0] ?? null
  }, [props.cny.tiers, props.selectedCnyAmount])

  const rawTierUrl =
    selectedTier?.target_url?.trim() || props.cny.shop_url?.trim() || ''
  const hasValidPurchaseUrl = isSafeExternalHttpUrl(rawTierUrl)
  const rawShopUrl = props.cny.shop_url?.trim() || rawTierUrl
  const hasValidShopUrl = isSafeExternalHttpUrl(rawShopUrl)

  const estimatedUsdDisplay = selectedTier
    ? String(
        selectedTier.estimated_usd ??
          computeFallbackUsd(selectedTier.cny_amount, exchangeRate)
      )
    : '0.00'

  const handleRedeemSubmit = async () => {
    if (!redemptionCode.trim()) {
      toast.error(t('Please enter a redemption code'))
      return
    }
    const ok = await redeemCode(redemptionCode.trim())
    if (ok) {
      setRedemptionCode('')
      props.onRedeemSuccess?.()
    }
  }

  return (
    <div className='space-y-4'>
      {props.cny.enabled ? (
        <div className='bg-card rounded-xl border p-4 sm:p-6'>
          {/* Top: Select Recharge Amount */}
          <div className='space-y-3.5'>
            <div className='flex flex-wrap items-center justify-between gap-2.5'>
              <h3 className='text-sm font-semibold sm:text-base'>
                {t('Select Recharge Amount')}
              </h3>
              <div
                data-testid='ace-pay-cny-rate-badge'
                aria-label={t('¥{{rate}} = $1 site credit', {
                  rate: exchangeRate,
                })}
                className='border-primary/40 bg-primary/12 text-primary dark:border-primary/55 dark:bg-primary/20 inline-flex items-center gap-1.5 rounded-full border px-3.5 py-1 text-sm font-semibold shadow-xs dark:text-[color-mix(in_oklch,var(--primary)_68%,var(--foreground))]'
              >
                <span className='font-mono font-bold tabular-nums'>
                  ¥{exchangeRate} = $1
                </span>{' '}
                <span>{t('site credit')}</span>
              </div>
            </div>

            {tiers.length > 0 ? (
              <div className='grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6'>
                {tiers.map((tier) => {
                  const isSelected =
                    selectedTier?.cny_amount === tier.cny_amount
                  return (
                    <button
                      key={tier.cny_amount}
                      type='button'
                      aria-pressed={isSelected}
                      onClick={() => props.onSelectCnyAmount(tier.cny_amount)}
                      className={cn(
                        'relative flex h-12 items-center justify-center rounded-lg border px-3 text-sm font-semibold transition-all outline-none focus-visible:ring-2 focus-visible:ring-ring/50 sm:h-13 sm:text-base',
                        isSelected
                          ? 'border-primary bg-primary/10 text-foreground shadow-xs'
                          : 'border-border bg-background/60 text-foreground/90 hover:border-foreground/30 hover:bg-muted/40'
                      )}
                    >
                      <span className='font-mono tabular-nums'>
                        ¥ {formatNumber(tier.cny_amount, locale)}
                      </span>
                      {isSelected ? (
                        <span
                          className='bg-primary/20 text-primary absolute top-1.5 right-1.5 flex size-4 items-center justify-center rounded-full'
                          aria-hidden='true'
                        >
                          <Check className='size-2.5 stroke-[3]' />
                        </span>
                      ) : null}
                    </button>
                  )
                })}
              </div>
            ) : (
              <Alert>
                <AlertDescription>
                  {t('No CNY recharge tiers are configured yet.')}
                </AlertDescription>
              </Alert>
            )}
          </div>

          {/* Middle: Select Payment Method */}
          <div className='mt-6 space-y-3.5 border-t pt-5'>
            <div className='flex flex-wrap items-center justify-between gap-2.5'>
              <h3 className='text-sm font-semibold sm:text-base'>
                {t('Select Payment Method')}
              </h3>
              {selectedTier ? (
                <div
                  data-testid='ace-pay-cny-payable-summary'
                  aria-label={t('Pay ¥{{cny}} · Est. ${{usd}} site credit', {
                    cny: formatNumber(selectedTier.cny_amount, locale),
                    usd: estimatedUsdDisplay,
                  })}
                  className='border-primary/35 bg-primary/8 text-foreground dark:border-primary/45 dark:bg-primary/14 inline-flex flex-wrap items-center gap-x-2.5 gap-y-1 rounded-lg border px-3.5 py-1.5 text-sm font-medium shadow-xs'
                >
                  <span className='inline-flex items-baseline gap-1.5'>
                    <span className='text-foreground/80 text-xs font-medium sm:text-sm'>
                      {t('Payable')}
                    </span>{' '}
                    <span
                      data-testid='ace-pay-cny-payable-amount'
                      className='text-foreground font-mono text-base font-bold tabular-nums sm:text-lg'
                    >
                      ¥{formatNumber(selectedTier.cny_amount, locale)}
                    </span>
                  </span>{' '}
                  <span
                    className='text-primary/70 font-semibold select-none'
                    aria-hidden='true'
                  >
                    ·
                  </span>{' '}
                  <span className='inline-flex items-baseline gap-1.5'>
                    <span className='text-foreground/80 text-xs font-medium sm:text-sm'>
                      {t('Est.')}
                    </span>{' '}
                    <span
                      data-testid='ace-pay-cny-estimated-usd'
                      className='font-mono text-base font-bold text-emerald-600 tabular-nums sm:text-lg dark:text-emerald-400'
                    >
                      ${estimatedUsdDisplay}
                    </span>{' '}
                    <span className='text-foreground/80 text-xs font-medium sm:text-sm'>
                      {t('site credit')}
                    </span>
                  </span>
                </div>
              ) : null}
            </div>

            {hasValidPurchaseUrl ? (
              <a
                href={rawTierUrl}
                target='_blank'
                rel='noopener noreferrer'
                className='group border-primary/40 bg-primary/5 hover:border-primary hover:bg-primary/10 focus-visible:ring-ring/50 flex w-full items-center justify-between gap-3 rounded-xl border p-4 transition-colors focus-visible:ring-2 focus-visible:outline-none'
              >
                <div className='flex min-w-0 items-center gap-3'>
                  <IconBadge tone='info' size='md'>
                    <CreditCard className='size-4' />
                  </IconBadge>
                  <div className='min-w-0'>
                    <div className='text-foreground text-sm font-semibold sm:text-base'>
                      {t('Card Shop Purchase')}
                    </div>
                    <div className='text-muted-foreground text-xs'>
                      {t(
                        'Buy a code on Liandong Shop, then return here to redeem'
                      )}
                    </div>
                  </div>
                </div>
                <ExternalLink
                  className='text-muted-foreground group-hover:text-foreground size-4 shrink-0 transition-transform group-hover:translate-x-0.5'
                  aria-hidden='true'
                />
              </a>
            ) : (
              <div className='space-y-2'>
                <button
                  type='button'
                  disabled
                  aria-disabled='true'
                  className='bg-muted/30 flex w-full cursor-not-allowed items-center justify-between gap-3 rounded-xl border border-dashed p-4 text-left opacity-65'
                >
                  <div className='flex min-w-0 items-center gap-3'>
                    <IconBadge tone='neutral' size='md'>
                      <CreditCard className='size-4' />
                    </IconBadge>
                    <div className='min-w-0'>
                      <div className='text-foreground text-sm font-semibold'>
                        {t('Card Shop Purchase')}
                      </div>
                      <div className='text-muted-foreground text-xs'>
                        {t(
                          'Purchase link is not configured yet. Please contact the administrator.'
                        )}
                      </div>
                    </div>
                  </div>
                  <ExternalLink
                    className='text-muted-foreground size-4 shrink-0'
                    aria-hidden='true'
                  />
                </button>
              </div>
            )}
          </div>
        </div>
      ) : null}

      {/* Bottom: Redeem to Balance */}
      <div
        data-ace-pay-section={props.redemptionSectionId ?? 'redemption'}
        className='bg-card rounded-xl border'
      >
        {props.cny.enable_redemption !== false ? (
          <div className='grid gap-4 p-4 sm:p-6 md:grid-cols-[minmax(0,0.9fr)_minmax(0,1.35fr)] md:items-start'>
            <div className='space-y-2'>
              <div className='flex items-center gap-2'>
                <Gift
                  className='text-muted-foreground size-4'
                  aria-hidden='true'
                />
                <h3 className='text-sm font-semibold sm:text-base'>
                  {t('Redeem to Balance')}
                </h3>
              </div>
              <p className='text-muted-foreground text-xs leading-relaxed'>
                {t(
                  'Already have a redemption code? Paste it to credit your current account immediately.'
                )}
              </p>
              {hasValidShopUrl ? (
                <a
                  href={rawShopUrl}
                  target='_blank'
                  rel='noopener noreferrer'
                  className='text-primary inline-flex items-center gap-1 text-xs font-medium underline-offset-4 hover:underline'
                >
                  {t('Open Liandong Shop')}
                  <ExternalLink className='size-3' aria-hidden='true' />
                </a>
              ) : null}
            </div>

            <div className='space-y-2'>
              <Label
                htmlFor={props.redemptionInputId ?? 'ace-pay-redemption-code'}
                className='text-xs font-medium'
              >
                {t('Redemption Code')}
              </Label>
              <div className='flex items-center gap-2'>
                <Input
                  id={props.redemptionInputId ?? 'ace-pay-redemption-code'}
                  data-ace-pay-input={
                    props.redemptionInputId ?? 'redemption-code'
                  }
                  value={redemptionCode}
                  onChange={(event) => setRedemptionCode(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault()
                      void handleRedeemSubmit()
                    }
                  }}
                  placeholder={t('Enter your redemption code')}
                  className='h-10 min-w-0 flex-1'
                />
                <Button
                  type='button'
                  onClick={() => void handleRedeemSubmit()}
                  disabled={redeeming || !redemptionCode.trim()}
                  className='h-10 px-4'
                >
                  {redeeming ? (
                    <Loader2 className='size-4 animate-spin' />
                  ) : null}
                  {t('Redeem ->')}
                </Button>
              </div>
              <p className='text-muted-foreground text-[11px]'>
                {t(
                  'Each code can only be used once and is case-sensitive. Balance will be credited to your current signed-in account.'
                )}
              </p>
            </div>
          </div>
        ) : (
          <div className='p-4 sm:p-6'>
            <Alert>
              <AlertDescription>
                {t(
                  'Redemption codes are disabled until the administrator confirms compliance terms.'
                )}
              </AlertDescription>
            </Alert>
          </div>
        )}

        <Collapsible open={aboutOpen} onOpenChange={setAboutOpen}>
          <div className='border-t px-4 py-3 sm:px-6'>
            <CollapsibleTrigger className='text-muted-foreground hover:text-foreground flex w-full items-center justify-between text-left text-xs font-medium transition-colors'>
              <span>{t('About Redemption Codes')}</span>
              <ChevronDown
                className={cn(
                  'size-4 shrink-0 transition-transform',
                  aboutOpen && 'rotate-180'
                )}
                aria-hidden='true'
              />
            </CollapsibleTrigger>
            <CollapsibleContent className='text-muted-foreground pt-2.5 text-xs leading-relaxed'>
              <ul className='list-disc space-y-1 pl-4'>
                <li>
                  {t(
                    'Purchase a redemption code for your selected tier on Liandong Shop, then paste the code above to redeem instantly.'
                  )}
                </li>
                <li>
                  {t(
                    'Site credit is converted according to the configured CNY exchange rate (¥{{rate}} = $1.00).',
                    { rate: exchangeRate }
                  )}
                </li>
              </ul>
            </CollapsibleContent>
          </div>
        </Collapsible>
      </div>
    </div>
  )
}
