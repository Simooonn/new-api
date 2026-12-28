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
import {
  CheckCircle2,
  Download,
  FileText,
  Loader2,
  ShieldAlert,
  Sparkles,
  Ticket,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import { ACE_PAY_DEFAULT_CNY_RATE } from '../constants'
import { useBatchCreateAcePayCnyRedemptions } from '../hooks/use-ace-pay'
import type { AcePayBatchRedemptionResult } from '../types'

const BATCH_COUNT_PRESETS = [100, 500, 1000, 2000, 5000] as const
const BATCH_MIN_COUNT = 1
const BATCH_MAX_COUNT = 5000
const PREVIEW_MAX_LINES = 50

export interface AcePayTierCardDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  cnyAmount: number | null
  exchangeRate: string
  complianceConfirmed?: boolean
  initialTab?: 'generate' | 'copywriting'
}

function normalizeExchangeRate(raw: string): {
  display: string
  numeric: number
} {
  const trimmed = raw.trim()
  const parsed = Number.parseFloat(trimmed)
  if (Number.isFinite(parsed) && parsed > 0) {
    return { display: trimmed, numeric: parsed }
  }
  return {
    display: ACE_PAY_DEFAULT_CNY_RATE,
    numeric: Number.parseFloat(ACE_PAY_DEFAULT_CNY_RATE),
  }
}

function parseBatchCount(raw: string): number | null {
  const trimmed = raw.trim()
  if (!/^\d+$/.test(trimmed)) return null
  const parsed = Number.parseInt(trimmed, 10)
  if (!Number.isSafeInteger(parsed)) return null
  return parsed
}

function buildShopListingCopy(params: {
  cnyAmount: number
  exchangeRate: string
  estimatedUsd: string
  t: TFunction
}): {
  title: string
  description: string
  isEnterpriseTier: boolean
} {
  const isEnterpriseTier = params.cnyAmount >= 1000
  const title = isEnterpriseTier
    ? params.t(
        'Enterprise & High-Volume Dedicated · ¥{{cny}} API Service Credit Voucher (Est. ${{usd}} Site Credit)',
        {
          cny: params.cnyAmount,
          usd: params.estimatedUsd,
        }
      )
    : params.t(
        'API Call Credit Voucher · ¥{{cny}} Face Value (Est. ${{usd}} Site Credit) | Auto-Delivery',
        {
          cny: params.cnyAmount,
          usd: params.estimatedUsd,
        }
      )

  const sectionDelivery = params.t(
    '1. Delivery Spec: Each unit purchased automatically issues 1 unique single-use CDK redemption code (¥{{cny}} face value, converted at ¥{{rate}} = $1.00 to ${{usd}} site credit). Once redeemed, the USD credit is added to your current account immediately and billed by actual model token consumption.',
    {
      cny: params.cnyAmount,
      rate: params.exchangeRate,
      usd: params.estimatedUsd,
    }
  )

  const sectionNotice = isEnterpriseTier
    ? params.t(
        '2. Purchase Notice: Please verify the current exchange rate and account demand in the platform console recharge center before ordering. This high-value tier is designed for high-frequency teams and enterprise clients who have completed integration testing; first-time users are advised to test with a standard tier first.'
      )
    : params.t(
        '2. Purchase Notice: Please verify the current exchange rate and account demand in the platform console recharge center before ordering (high-value tiers are available for verified high-frequency or enterprise workloads). Digital codes take effect immediately upon redemption and cannot be refunded or transferred across accounts.'
      )

  const sectionCompliance = params.t(
    '3. Service Scope & Compliance: Please access services through the original console entry point. The platform complies with applicable local laws and risk-control requirements, and does not provide services to restricted jurisdictions or for any unlawful or prohibited use.'
  )

  const sectionSupport = params.t(
    '4. Redemption & Support: After payment, extract the card code from your order details page and paste it in the console under "Wallet -> Redeem to Balance" for instant credit. If an issue occurs, contact support with your "LD"-prefixed order number and a console error screenshot. Never share your full redemption code in public channels.'
  )

  return {
    title,
    description: [
      sectionDelivery,
      sectionNotice,
      sectionCompliance,
      sectionSupport,
    ].join('\n\n'),
    isEnterpriseTier,
  }
}

export function AcePayTierCardDialog(props: AcePayTierCardDialogProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const batchCreateMutation = useBatchCreateAcePayCnyRedemptions()
  const { copyToClipboard } = useCopyToClipboard({ notify: false })

  const [activeTab, setActiveTab] = useState<'generate' | 'copywriting'>(
    props.initialTab ?? 'generate'
  )
  const [countInput, setCountInput] = useState('1000')
  const [batchName, setBatchName] = useState('')
  const [generatedResult, setGeneratedResult] =
    useState<AcePayBatchRedemptionResult | null>(null)

  const cnyAmount =
    props.cnyAmount && props.cnyAmount > 0 ? props.cnyAmount : null
  const rateInfo = useMemo(
    () => normalizeExchangeRate(props.exchangeRate),
    [props.exchangeRate]
  )

  const activeGenerated =
    generatedResult && cnyAmount && generatedResult.cny_amount === cnyAmount
      ? generatedResult
      : null

  const estimatedUsd = useMemo(() => {
    if (activeGenerated?.estimated_usd) {
      return activeGenerated.estimated_usd
    }
    if (!cnyAmount) return '0.00'
    return (cnyAmount / rateInfo.numeric).toFixed(2)
  }, [activeGenerated?.estimated_usd, cnyAmount, rateInfo.numeric])

  const parsedCount = parseBatchCount(countInput)
  const isCountOutOfRange =
    parsedCount !== null &&
    (parsedCount < BATCH_MIN_COUNT || parsedCount > BATCH_MAX_COUNT)
  const isCountInvalidFormat = countInput.trim() !== '' && parsedCount === null
  const isCountValid =
    parsedCount !== null &&
    parsedCount >= BATCH_MIN_COUNT &&
    parsedCount <= BATCH_MAX_COUNT

  const allKeysText = useMemo(() => {
    if (!activeGenerated || activeGenerated.keys.length === 0) return ''
    return activeGenerated.keys.join('\n')
  }, [activeGenerated])

  const previewKeysText = useMemo(() => {
    if (!activeGenerated || activeGenerated.keys.length === 0) return ''
    if (activeGenerated.keys.length <= PREVIEW_MAX_LINES) {
      return allKeysText
    }
    return activeGenerated.keys.slice(0, PREVIEW_MAX_LINES).join('\n')
  }, [activeGenerated, allKeysText])

  const listingCopy = useMemo(() => {
    if (!cnyAmount) {
      return { title: '', description: '', isEnterpriseTier: false }
    }
    return buildShopListingCopy({
      cnyAmount,
      exchangeRate: rateInfo.display,
      estimatedUsd,
      t,
    })
  }, [cnyAmount, estimatedUsd, rateInfo.display, t])

  if (!cnyAmount) {
    return null
  }

  const formattedCny = formatNumber(cnyAmount, locale)
  const complianceBlocked = props.complianceConfirmed === false
  const canGenerate =
    !batchCreateMutation.isPending && !complianceBlocked && isCountValid

  const handleGenerate = async () => {
    if (!canGenerate || parsedCount === null) return
    try {
      const created = await batchCreateMutation.mutateAsync({
        cny_amount: cnyAmount,
        count: parsedCount,
        exchange_rate: rateInfo.display,
        name: batchName.trim() || undefined,
      })
      setGeneratedResult(created)
      let autoCopied = false
      if (created.keys.length > 0) {
        try {
          autoCopied = await copyToClipboard(created.keys.join('\n'))
        } catch {
          autoCopied = false
        }
      }
      if (autoCopied) {
        toast.success(
          t(
            'Successfully generated {{count}} redemption cards and copied to clipboard',
            {
              count: created.keys.length,
            }
          )
        )
      } else {
        toast.success(
          t('Successfully generated {{count}} redemption cards', {
            count: created.keys.length,
          })
        )
      }
    } catch (error) {
      handleServerError(error, t('Failed to generate redemption codes'))
    }
  }

  const handleDownloadTxt = () => {
    if (!activeGenerated || activeGenerated.keys.length === 0) return
    const content = `${allKeysText}\n`
    const blob = new Blob([content], {
      type: 'text/plain;charset=utf-8',
    })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `acepay-cny${activeGenerated.cny_amount}-${activeGenerated.keys.length}pcs.txt`
    document.body.append(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Batch Cards & Shop Listing Copy · ¥{{cny}}', {
        cny: formattedCny,
      })}
      description={t(
        'Generate 1–5,000 ready-to-import redemption codes or copy compliant Liandong Shop listing text for this CNY tier'
      )}
      contentClassName='sm:max-w-2xl'
      bodyClassName='space-y-4'
      footer={
        <Button
          type='button'
          variant='outline'
          onClick={() => props.onOpenChange(false)}
        >
          {t('Close')}
        </Button>
      }
    >
      {/* Tier & Rate Summary Strip */}
      <div className='border-primary/30 bg-primary/8 dark:border-primary/45 dark:bg-primary/14 grid grid-cols-3 gap-3 rounded-xl border p-3.5 shadow-xs'>
        <div className='space-y-0.5'>
          <div className='text-muted-foreground text-xs'>
            {t('Tier Denomination')}
          </div>
          <div
            data-testid='ace-pay-tier-dialog-cny'
            className='text-foreground font-mono text-base font-bold tabular-nums sm:text-lg'
          >
            ¥{formattedCny}
          </div>
        </div>
        <div className='space-y-0.5'>
          <div className='text-muted-foreground text-xs'>
            {t('Current Rate')}
          </div>
          <div
            data-testid='ace-pay-tier-dialog-rate'
            className='text-primary font-mono text-base font-bold tabular-nums sm:text-lg dark:text-[color-mix(in_oklch,var(--primary)_70%,var(--foreground))]'
          >
            ¥{rateInfo.display} = $1
          </div>
        </div>
        <div className='space-y-0.5'>
          <div className='text-muted-foreground text-xs'>
            {t('Credit per Card')}
          </div>
          <div
            data-testid='ace-pay-tier-dialog-usd'
            className='font-mono text-base font-bold text-emerald-600 tabular-nums sm:text-lg dark:text-emerald-400'
          >
            ${estimatedUsd}
          </div>
        </div>
      </div>

      <Tabs
        value={activeTab}
        onValueChange={(value) => {
          if (value === 'generate' || value === 'copywriting') {
            setActiveTab(value)
          }
        }}
        className='gap-4'
      >
        <TabsList
          variant='line'
          className='w-full justify-start gap-5 border-b pb-1'
        >
          <TabsTrigger value='generate' className='gap-1.5 px-1 text-sm'>
            <Ticket className='size-3.5' aria-hidden='true' />
            <span>{t('Batch Generate Cards')}</span>
          </TabsTrigger>
          <TabsTrigger value='copywriting' className='gap-1.5 px-1 text-sm'>
            <FileText className='size-3.5' aria-hidden='true' />
            <span>{t('Liandong Shop Listing Copy')}</span>
          </TabsTrigger>
        </TabsList>

        {/* Tab A: Batch Generate Redemption Cards */}
        <TabsContent value='generate' className='space-y-4'>
          {complianceBlocked ? (
            <Alert variant='destructive'>
              <ShieldAlert className='size-4' />
              <AlertDescription>
                {t(
                  'Payment compliance terms must be confirmed in Payment Gateway settings before generating redemption cards.'
                )}
              </AlertDescription>
            </Alert>
          ) : null}

          <div className='grid gap-4 sm:grid-cols-2'>
            <div className='space-y-2'>
              <Label htmlFor='ace-pay-batch-card-count'>
                {t('Card Quantity (1–5,000)')}
              </Label>
              <Input
                id='ace-pay-batch-card-count'
                type='number'
                min={BATCH_MIN_COUNT}
                max={BATCH_MAX_COUNT}
                step={1}
                value={countInput}
                aria-invalid={isCountOutOfRange || isCountInvalidFormat}
                onChange={(event) => setCountInput(event.target.value)}
                className='font-mono tabular-nums'
              />
              <div className='flex flex-wrap gap-1.5'>
                {BATCH_COUNT_PRESETS.map((preset) => {
                  const isSelected = parsedCount === preset
                  return (
                    <Button
                      key={preset}
                      type='button'
                      size='xs'
                      variant={isSelected ? 'default' : 'outline'}
                      onClick={() => setCountInput(String(preset))}
                      className='font-mono tabular-nums'
                    >
                      {formatNumber(preset, locale)}
                    </Button>
                  )
                })}
              </div>
              {isCountOutOfRange || isCountInvalidFormat ? (
                <p role='alert' className='text-destructive text-xs'>
                  {t('Redemption batch count must be between 1 and 5000')}
                </p>
              ) : null}
            </div>

            <div className='space-y-2'>
              <Label htmlFor='ace-pay-batch-card-name'>
                {t('Batch Name (Optional)')}
              </Label>
              <Input
                id='ace-pay-batch-card-name'
                value={batchName}
                maxLength={20}
                onChange={(event) => setBatchName(event.target.value)}
                placeholder={`AcePay-CNY${cnyAmount}`}
              />
              <p className='text-muted-foreground text-xs'>
                {t(
                  'Leave blank to auto-name by denomination and date for easy tracking in Redemption Codes'
                )}
              </p>
            </div>
          </div>

          <div className='flex items-center justify-end'>
            <Button
              type='button'
              disabled={!canGenerate}
              onClick={() => void handleGenerate()}
              className='gap-1.5'
            >
              {batchCreateMutation.isPending ? (
                <Loader2 className='size-4 animate-spin' />
              ) : (
                <Sparkles className='size-4' aria-hidden='true' />
              )}
              <span>{t('Generate Cards Now')}</span>
            </Button>
          </div>

          {activeGenerated && activeGenerated.keys.length > 0 ? (
            <div className='space-y-3 rounded-xl border border-emerald-500/35 bg-emerald-500/6 p-4'>
              <div className='flex flex-wrap items-center justify-between gap-2'>
                <div className='flex flex-wrap items-center gap-2'>
                  <CheckCircle2
                    className='size-4 text-emerald-600 dark:text-emerald-400'
                    aria-hidden='true'
                  />
                  <span className='text-sm font-semibold'>
                    {t('Generated {{count}} Cards', {
                      count: activeGenerated.keys.length,
                    })}
                  </span>
                  {activeGenerated.name ? (
                    <StatusBadge
                      label={activeGenerated.name}
                      variant='neutral'
                      size='sm'
                      copyable={false}
                    />
                  ) : null}
                </div>

                <div className='flex flex-wrap items-center gap-2'>
                  <CopyButton
                    value={allKeysText}
                    variant='default'
                    size='sm'
                    iconClassName='mr-1.5 size-3.5'
                    tooltip={t(
                      'Copy all codes (one per line) to paste directly into Liandong Shop'
                    )}
                    aria-label={t('Copy All Cards')}
                  >
                    {t('Copy All Cards')}
                  </CopyButton>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    onClick={handleDownloadTxt}
                    className='gap-1.5'
                  >
                    <Download className='size-3.5' aria-hidden='true' />
                    <span>{t('Download .txt File')}</span>
                  </Button>
                </div>
              </div>

              <Textarea
                readOnly
                rows={7}
                value={previewKeysText}
                aria-label={t('Generated card codes preview')}
                data-testid='ace-pay-generated-keys-preview'
                className='bg-background/80 font-mono text-xs leading-relaxed'
              />

              <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-2 text-xs'>
                <span>
                  {activeGenerated.keys.length > PREVIEW_MAX_LINES
                    ? t(
                        'Previewing first {{preview}} of {{total}} lines. Copy and .txt download include all {{total}} codes (one code per line).',
                        {
                          preview: PREVIEW_MAX_LINES,
                          total: activeGenerated.keys.length,
                        }
                      )
                    : t(
                        'Showing all {{total}} codes (one code per line, ready for Liandong Shop import).',
                        {
                          total: activeGenerated.keys.length,
                        }
                      )}
                </span>
                <code className='font-mono text-[11px]'>
                  acepay-cny{activeGenerated.cny_amount}-
                  {activeGenerated.keys.length}pcs.txt
                </code>
              </div>
            </div>
          ) : null}
        </TabsContent>

        {/* Tab B: Compliant Liandong Shop Listing Copy */}
        <TabsContent value='copywriting' className='space-y-4'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <p className='text-muted-foreground text-xs'>
              {t(
                'Original risk-control-friendly product copy generated from current tier and rate. Ready to paste into Liandong Shop.'
              )}
            </p>
            <StatusBadge
              label={
                listingCopy.isEnterpriseTier
                  ? t('Enterprise / Large Tier (>= ¥1,000)')
                  : t('Standard Tier (< ¥1,000)')
              }
              variant={listingCopy.isEnterpriseTier ? 'info' : 'success'}
              copyable={false}
            />
          </div>

          <div className='space-y-2'>
            <div className='flex items-center justify-between gap-2'>
              <Label htmlFor='ace-pay-shop-listing-title'>
                {t('Recommended Product Title')}
              </Label>
              <CopyButton
                value={listingCopy.title}
                variant='outline'
                size='sm'
                iconClassName='mr-1 size-3'
                tooltip={t('Copy recommended product title')}
                aria-label={t('Copy Title')}
              >
                {t('Copy Title')}
              </CopyButton>
            </div>
            <Input
              id='ace-pay-shop-listing-title'
              readOnly
              value={listingCopy.title}
              data-testid='ace-pay-listing-title'
              className='bg-muted/30 font-medium'
            />
          </div>

          <div className='space-y-2'>
            <div className='flex items-center justify-between gap-2'>
              <Label htmlFor='ace-pay-shop-listing-desc'>
                {t('Recommended Product Description')}
              </Label>
              <CopyButton
                value={listingCopy.description}
                variant='outline'
                size='sm'
                iconClassName='mr-1 size-3'
                tooltip={t('Copy recommended product description')}
                aria-label={t('Copy Description')}
              >
                {t('Copy Description')}
              </CopyButton>
            </div>
            <Textarea
              id='ace-pay-shop-listing-desc'
              readOnly
              rows={11}
              value={listingCopy.description}
              data-testid='ace-pay-listing-description'
              className='bg-muted/30 text-xs leading-relaxed'
            />
          </div>
        </TabsContent>
      </Tabs>
    </Dialog>
  )
}
