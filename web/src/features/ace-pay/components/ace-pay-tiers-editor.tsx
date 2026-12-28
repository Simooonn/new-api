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
import { Plus, Ticket, Trash2, X } from 'lucide-react'
import { useState } from 'react'
import { useFieldArray, useWatch, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { safeNumberFieldProps } from '@/features/system-settings/utils/numeric-field'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { ACE_PAY_DEFAULT_CNY_RATE } from '../constants'
import type { AcePayAdminFormValues } from '../lib/admin-schema'
import { AcePayTierCardDialog } from './ace-pay-tier-card-dialog'

interface AcePayCnyTiersEditorProps {
  form: UseFormReturn<AcePayAdminFormValues>
  disabled?: boolean
  complianceConfirmed?: boolean
}

export function AcePayCnyTiersEditor(props: AcePayCnyTiersEditorProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { fields, append, remove } = useFieldArray({
    control: props.form.control,
    name: 'cny_tiers',
  })
  const [watchedTiers, watchedExchangeRate] = useWatch({
    control: props.form.control,
    name: ['cny_tiers', 'cny_exchange_rate'],
  })
  const [cardDialogState, setCardDialogState] = useState<{
    open: boolean
    cnyAmount: number | null
    sessionId: number
  }>({
    open: false,
    cnyAmount: null,
    sessionId: 0,
  })

  const handleAddTier = () => {
    const existingAmounts = new Set(
      props.form.getValues('cny_tiers').map((item) => item.cny_amount)
    )
    let candidate = 100
    while (existingAmounts.has(candidate)) {
      candidate += 50
    }
    append({ cny_amount: candidate, shop_url: '' })
  }

  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div>
          <div className='text-sm font-medium'>{t('CNY Recharge Tiers')}</div>
          <p className='text-muted-foreground text-xs'>
            {t(
              'Configure preset CNY amounts and optional per-tier card shop purchase links (falls back to global shop link when empty)'
            )}
          </p>
        </div>
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={props.disabled}
          onClick={handleAddTier}
        >
          <Plus className='size-3.5' />
          {t('Add Tier')}
        </Button>
      </div>

      {fields.length === 0 ? (
        <div className='text-muted-foreground rounded-lg border border-dashed p-5 text-center text-xs'>
          {t('No CNY recharge tiers configured. Click "Add Tier" to add one.')}
        </div>
      ) : (
        <div className='space-y-2.5'>
          {fields.map((item, index) => {
            const liveAmount =
              watchedTiers?.[index]?.cny_amount ?? item.cny_amount
            const hasValidAmount =
              typeof liveAmount === 'number' &&
              Number.isSafeInteger(liveAmount) &&
              liveAmount > 0

            return (
              <div
                key={item.id}
                className='bg-background/60 grid gap-3 rounded-lg border p-3 sm:grid-cols-[150px_minmax(0,1fr)_auto] sm:items-start'
              >
                <FormField
                  control={props.form.control}
                  name={`cny_tiers.${index}.cny_amount`}
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className='text-xs'>
                        {t('Amount (CNY ¥)')}
                      </FormLabel>
                      <FormControl>
                        <Input
                          type='number'
                          min={1}
                          step={1}
                          disabled={props.disabled}
                          {...safeNumberFieldProps(field)}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormField
                  control={props.form.control}
                  name={`cny_tiers.${index}.shop_url`}
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel className='text-xs'>
                        {t('Tier Purchase Link (Optional)')}
                      </FormLabel>
                      <FormControl>
                        <Input
                          {...field}
                          disabled={props.disabled}
                          placeholder={t(
                            'https://... (leave blank to use global Liandong Shop URL)'
                          )}
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <div className='flex flex-wrap items-center justify-end gap-1.5 sm:pt-6'>
                  <Button
                    type='button'
                    variant='outline'
                    size='sm'
                    disabled={props.disabled || !hasValidAmount}
                    aria-label={t(
                      'Batch Cards / Listing Copy for ¥{{amount}}',
                      {
                        amount: hasValidAmount
                          ? formatNumber(liveAmount, locale)
                          : '',
                      }
                    )}
                    onClick={() =>
                      setCardDialogState((prev) => ({
                        open: true,
                        cnyAmount: liveAmount,
                        sessionId: prev.sessionId + 1,
                      }))
                    }
                    className='border-primary/35 bg-primary/8 text-primary hover:bg-primary/14 hover:text-primary dark:border-primary/45 dark:bg-primary/15 gap-1.5 dark:text-[color-mix(in_oklch,var(--primary)_70%,var(--foreground))]'
                  >
                    <Ticket className='size-3.5' aria-hidden='true' />
                    <span>{t('Batch Cards / Listing Copy')}</span>
                  </Button>
                  <Button
                    type='button'
                    variant='ghost'
                    size='icon-sm'
                    disabled={props.disabled}
                    aria-label={t('Remove tier {{amount}}', {
                      amount: formatNumber(
                        hasValidAmount ? liveAmount : item.cny_amount,
                        locale
                      ),
                    })}
                    onClick={() => remove(index)}
                  >
                    <Trash2 className='text-destructive size-4' />
                  </Button>
                </div>
              </div>
            )
          })}
        </div>
      )}

      <AcePayTierCardDialog
        key={cardDialogState.sessionId}
        open={cardDialogState.open}
        onOpenChange={(open) =>
          setCardDialogState((prev) => ({ ...prev, open }))
        }
        cnyAmount={cardDialogState.cnyAmount}
        exchangeRate={watchedExchangeRate ?? ACE_PAY_DEFAULT_CNY_RATE}
        complianceConfirmed={props.complianceConfirmed}
      />
    </div>
  )
}

interface AcePayCryptoPresetsEditorProps {
  value: number[]
  onChange: (next: number[]) => void
  disabled?: boolean
}

export function AcePayCryptoPresetsEditor(
  props: AcePayCryptoPresetsEditorProps
) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [draft, setDraft] = useState('')

  const handleAdd = () => {
    const parsed = Number.parseInt(draft.trim(), 10)
    if (!Number.isSafeInteger(parsed) || parsed <= 0) return
    const merged = [...new Set([...props.value, parsed])].sort((a, b) => a - b)
    props.onChange(merged)
    setDraft('')
  }

  const handleRemove = (target: number) => {
    props.onChange(props.value.filter((item) => item !== target))
  }

  return (
    <div className='space-y-3'>
      <div>
        <Label htmlFor='ace-pay-new-crypto-preset' className='text-sm'>
          {t('Quick Amount Presets (USDC / USDT)')}
        </Label>
        <p className='text-muted-foreground mt-0.5 text-xs'>
          {t('Quick-select buttons displayed below the crypto amount input')}
        </p>
      </div>

      {props.value.length > 0 ? (
        <div className='flex flex-wrap gap-2'>
          {props.value.map((preset) => (
            <StatusBadge
              key={preset}
              variant='neutral'
              copyable={false}
              className='gap-1.5 px-2.5 py-1 text-xs'
            >
              <span className='font-mono tabular-nums'>
                {formatNumber(preset, locale)}
              </span>
              <Button
                type='button'
                variant='ghost'
                size='icon-xs'
                disabled={props.disabled}
                className='size-4 p-0'
                aria-label={t('Remove preset {{amount}}', { amount: preset })}
                onClick={() => handleRemove(preset)}
              >
                <X className='size-3' />
              </Button>
            </StatusBadge>
          ))}
        </div>
      ) : (
        <div className='text-muted-foreground text-xs'>
          {t('No presets configured')}
        </div>
      )}

      <div className='flex max-w-xs items-center gap-2'>
        <Input
          id='ace-pay-new-crypto-preset'
          type='number'
          min={1}
          step={1}
          disabled={props.disabled}
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault()
              handleAdd()
            }
          }}
          placeholder={t('e.g. 50')}
          className='h-8'
        />
        <Button
          type='button'
          variant='outline'
          size='sm'
          disabled={
            props.disabled ||
            !draft.trim() ||
            Number.parseInt(draft.trim(), 10) <= 0
          }
          onClick={handleAdd}
        >
          <Plus className='size-3.5' />
          {t('Add')}
        </Button>
      </div>
    </div>
  )
}
