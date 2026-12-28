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
import { RotateCcw, Trash2 } from 'lucide-react'
import { useWatch, type UseFormReturn } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { PasswordInput } from '@/components/password-input'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  SettingsControlChildren,
  SettingsControlGroup,
  SettingsFormGrid,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '@/features/system-settings/components/settings-form-layout'
import { safeNumberFieldProps } from '@/features/system-settings/utils/numeric-field'

import type {
  AcePayAdminFormValues,
  AcePayChainFieldMap,
} from '../lib/admin-schema'
import { AcePayChainIcon } from './ace-pay-icons'

interface AcePayChainConfigCardProps {
  form: UseFormReturn<AcePayAdminFormValues>
  meta: AcePayChainFieldMap
  disabled?: boolean
}

export function AcePayChainConfigCard(props: AcePayChainConfigCardProps) {
  const { t } = useTranslation()
  const chainEnabled = useWatch({
    control: props.form.control,
    name: props.meta.enabledField,
  })
  const rpcConfigured = useWatch({
    control: props.form.control,
    name: props.meta.rpcConfiguredField,
  })
  const clearRpc = useWatch({
    control: props.form.control,
    name: props.meta.clearRpcField,
  })

  let rpcBadgeLabel = t('Using built-in public RPC')
  let rpcBadgeVariant: 'default' | 'secondary' | 'warning' | 'outline' =
    'outline'
  if (clearRpc) {
    rpcBadgeLabel = t('Will clear custom RPC on save')
    rpcBadgeVariant = 'warning'
  } else if (rpcConfigured) {
    rpcBadgeLabel = t('Custom RPC configured')
    rpcBadgeVariant = 'secondary'
  }

  return (
    <SettingsControlGroup>
      <FormField
        control={props.form.control}
        name={props.meta.enabledField}
        render={({ field }) => (
          <SettingsSwitchItem className='py-1'>
            <SettingsSwitchContent>
              <div className='flex items-center gap-2'>
                <AcePayChainIcon chain={props.meta.chain} className='size-5' />
                <FormLabel className='text-sm font-semibold'>
                  {props.meta.title}
                </FormLabel>
                <Badge variant={rpcBadgeVariant}>{rpcBadgeLabel}</Badge>
              </div>
              <FormDescription>
                {t('Accept USDC and USDT transfers on {{network}}', {
                  network: props.meta.title,
                })}
              </FormDescription>
            </SettingsSwitchContent>
            <FormControl>
              <Switch
                checked={field.value}
                onCheckedChange={field.onChange}
                disabled={props.disabled}
              />
            </FormControl>
          </SettingsSwitchItem>
        )}
      />

      {chainEnabled ? (
        <SettingsControlChildren className='space-y-4 pt-2'>
          <SettingsFormGrid>
            <FormField
              control={props.form.control}
              name={props.meta.addressField}
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Receiving Wallet Address')}</FormLabel>
                  <FormControl>
                    <Input
                      {...field}
                      disabled={props.disabled}
                      placeholder={props.meta.addressPlaceholder}
                      className='font-mono text-xs'
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Public wallet address only. Private keys or mnemonics are never required.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />

            {props.meta.confirmationsField ? (
              <FormField
                control={props.form.control}
                name={props.meta.confirmationsField}
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Required Block Confirmations')}</FormLabel>
                    <FormControl>
                      <Input
                        type='number'
                        min={1}
                        max={200}
                        disabled={props.disabled}
                        {...safeNumberFieldProps(field)}
                      />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'Minimum block confirmations before crediting user quota'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            ) : (
              <div className='bg-background/50 text-muted-foreground flex flex-col justify-center space-y-1 rounded-lg border p-3 text-xs'>
                <span className='text-foreground font-medium'>
                  {t('Confirmation Policy')}
                </span>
                <span>
                  {t(
                    'Solana transfers are verified at finalized commitment on derived USDT / USDC Associated Token Accounts (ATA).'
                  )}
                </span>
              </div>
            )}
          </SettingsFormGrid>

          <FormField
            control={props.form.control}
            name={props.meta.rpcField}
            render={({ field }) => (
              <FormItem>
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <FormLabel>{t('Custom JSON-RPC URL (Optional)')}</FormLabel>
                  {rpcConfigured ? (
                    <Button
                      type='button'
                      variant='ghost'
                      size='xs'
                      disabled={props.disabled}
                      onClick={() => {
                        const nextClear = !clearRpc
                        props.form.setValue(
                          props.meta.clearRpcField,
                          nextClear,
                          { shouldDirty: true }
                        )
                        if (nextClear) {
                          props.form.setValue(props.meta.rpcField, '', {
                            shouldDirty: true,
                          })
                        }
                      }}
                    >
                      {clearRpc ? (
                        <>
                          <RotateCcw className='size-3' />
                          {t('Keep Existing Custom RPC')}
                        </>
                      ) : (
                        <>
                          <Trash2 className='text-destructive size-3' />
                          {t('Clear Custom RPC')}
                        </>
                      )}
                    </Button>
                  ) : null}
                </div>
                <FormControl>
                  <PasswordInput
                    {...field}
                    autoComplete='new-password'
                    disabled={props.disabled || clearRpc}
                    onChange={(event) => {
                      field.onChange(event.target.value)
                      if (event.target.value.trim() && clearRpc) {
                        props.form.setValue(props.meta.clearRpcField, false, {
                          shouldDirty: true,
                        })
                      }
                    }}
                    placeholder={
                      rpcConfigured
                        ? t('Leave blank to keep existing custom RPC URL')
                        : props.meta.defaultRpcHint
                    }
                  />
                </FormControl>
                <FormDescription>
                  {rpcConfigured
                    ? t(
                        'A custom RPC URL is saved. Leave empty to keep it unchanged, enter a new URL to replace it, or click Clear Custom RPC to fall back to {{fallback}}.',
                        { fallback: props.meta.defaultRpcHint }
                      )
                    : t(
                        'Leave empty to use the built-in read-only public endpoint ({{fallback}}).',
                        { fallback: props.meta.defaultRpcHint }
                      )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
        </SettingsControlChildren>
      ) : null}
    </SettingsControlGroup>
  )
}
