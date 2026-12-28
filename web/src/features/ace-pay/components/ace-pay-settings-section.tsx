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
import { zodResolver } from '@hookform/resolvers/zod'
import { Link } from '@tanstack/react-router'
import { CreditCard, ShieldAlert, Wallet } from 'lucide-react'
import { useEffect, useMemo } from 'react'
import { useForm, useWatch, type Resolver } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { TitledCard } from '@/components/ui/titled-card'
import { FormDirtyIndicator } from '@/features/system-settings/components/form-dirty-indicator'
import {
  SettingsForm,
  SettingsFormGrid,
  SettingsFormGridItem,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '@/features/system-settings/components/settings-form-layout'
import { SettingsPageFormActions } from '@/features/system-settings/components/settings-page-context'
import { SettingsSection } from '@/features/system-settings/components/settings-section'
import { safeNumberFieldProps } from '@/features/system-settings/utils/numeric-field'
import { handleServerError } from '@/lib/handle-server-error'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { DEFAULT_ACE_PAY_ADMIN_CONFIG } from '../constants'
import {
  useAcePayAdminConfig,
  useUpdateAcePayAdminConfig,
} from '../hooks/use-ace-pay'
import {
  ACE_PAY_ADMIN_CHAIN_CONFIGS,
  createAcePayAdminSchema,
  toAcePayAdminFormValues,
  toAcePayAdminSubmitPayload,
  type AcePayAdminFormValues,
} from '../lib/admin-schema'
import { AcePayAdminOrdersCard } from './ace-pay-admin-orders-card'
import { AcePayChainConfigCard } from './ace-pay-chain-config-card'
import {
  AcePayCnyTiersEditor,
  AcePayCryptoPresetsEditor,
} from './ace-pay-tiers-editor'

export interface AcePaySettingsSectionProps {
  complianceConfirmed?: boolean
}

export function AcePaySettingsSection(props: AcePaySettingsSectionProps) {
  const { t } = useTranslation()
  const userRole = useAuthStore((state) => state.auth.user?.role ?? 0)
  const isRoot = userRole >= ROLE.SUPER_ADMIN

  const configQuery = useAcePayAdminConfig(isRoot)
  const updateConfigMutation = useUpdateAcePayAdminConfig()

  const schema = useMemo(() => createAcePayAdminSchema(t), [t])

  const form = useForm<AcePayAdminFormValues>({
    resolver: zodResolver(schema) as unknown as Resolver<AcePayAdminFormValues>,
    defaultValues: toAcePayAdminFormValues(DEFAULT_ACE_PAY_ADMIN_CONFIG),
  })

  useEffect(() => {
    if (configQuery.data) {
      form.reset(toAcePayAdminFormValues(configQuery.data))
    }
  }, [configQuery.data, form])

  const [cnyEnabled, cryptoEnabled, cryptoPresets] = useWatch({
    control: form.control,
    name: ['cny_enabled', 'crypto_enabled', 'crypto_presets'],
  })

  const { isDirty, isSubmitting } = form.formState
  const isSaving = isSubmitting || updateConfigMutation.isPending

  const effectiveCompliance =
    props.complianceConfirmed !== false &&
    configQuery.data?.compliance_confirmed !== false

  const onSubmit = async (values: AcePayAdminFormValues) => {
    try {
      const payload = toAcePayAdminSubmitPayload(values)
      const saved = await updateConfigMutation.mutateAsync(payload)
      form.reset(toAcePayAdminFormValues(saved))
      toast.success(t('AcePay settings saved successfully'))
    } catch (error) {
      handleServerError(error, t('Failed to save AcePay settings'))
    }
  }

  const handleReset = () => {
    if (configQuery.data) {
      form.reset(toAcePayAdminFormValues(configQuery.data))
    }
  }

  return (
    <SettingsSection title={t('AcePay Recharge')}>
      {!effectiveCompliance ? (
        <Alert variant='destructive'>
          <ShieldAlert className='size-4' />
          <AlertTitle>
            {t('Payment Compliance Confirmation Required')}
          </AlertTitle>
          <AlertDescription>
            <span>
              {t(
                'AcePay recharge channels and manual order settlement remain inactive until compliance terms are confirmed in Payment Gateway settings.'
              )}
            </span>{' '}
            <Link
              to='/system-settings/billing/$section'
              params={{ section: 'payment' }}
              className='font-medium underline underline-offset-4'
            >
              {t('Go to Payment Gateway Settings')}
            </Link>
          </AlertDescription>
        </Alert>
      ) : null}

      {isRoot && configQuery.isLoading ? (
        <LoadingState message={t('Loading AcePay configuration...')} />
      ) : null}

      {isRoot && configQuery.isError && !configQuery.data ? (
        <ErrorState
          title={t('Failed to load AcePay configuration')}
          onRetry={() => void configQuery.refetch()}
        />
      ) : null}

      {!isRoot ? (
        <Alert>
          <AlertDescription>
            {t(
              'Only Super Administrators (Root) can modify AcePay channel and wallet configurations. You can view recharge orders below.'
            )}
          </AlertDescription>
        </Alert>
      ) : null}

      {isRoot && configQuery.data ? (
        <Form {...form}>
          <SettingsForm
            onSubmit={form.handleSubmit(onSubmit)}
            autoComplete='off'
          >
            <SettingsPageFormActions
              onSave={form.handleSubmit(onSubmit)}
              onReset={handleReset}
              isSaving={isSaving}
              isSaveDisabled={!isDirty}
              isResetDisabled={!isDirty}
            />
            <FormDirtyIndicator isDirty={isDirty} />

            {/* Global Switches */}
            <SettingsFormGridItem span='full'>
              <TitledCard
                title={t('General Channel Controls')}
                description={t(
                  'Control AcePay dual-tab recharge visibility and legacy top-up coexistence'
                )}
                icon={<Wallet className='size-4' />}
                iconTone='success'
                disableHoverEffect
                contentClassName='space-y-3'
              >
                <FormField
                  control={form.control}
                  name='enabled'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>{t('Enable AcePay Recharge')}</FormLabel>
                        <FormDescription>
                          {t(
                            'Display the AcePay CNY + USDT/USDC dual-tab recharge view in user wallets'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={isSaving}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />

                <FormField
                  control={form.control}
                  name='keep_legacy_topup'
                  render={({ field }) => (
                    <SettingsSwitchItem className='border-t pt-3'>
                      <SettingsSwitchContent>
                        <FormLabel>{t('Keep Legacy Recharge Panel')}</FormLabel>
                        <FormDescription>
                          {t(
                            'Continue showing the built-in online payment panel below AcePay when enabled'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={isSaving}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />
              </TitledCard>
            </SettingsFormGridItem>

            {/* CNY Card Shop Section */}
            <SettingsFormGridItem span='full'>
              <TitledCard
                title={t('CNY Payment (Card Shop + Redemption)')}
                description={t(
                  'Configure Liandong Shop card purchase links, CNY exchange rate, and preset tiers'
                )}
                icon={<CreditCard className='size-4' />}
                iconTone='warning'
                disableHoverEffect
                contentClassName='space-y-5'
              >
                <FormField
                  control={form.control}
                  name='cny_enabled'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>{t('Enable CNY Card Shop Tab')}</FormLabel>
                        <FormDescription>
                          {t(
                            'Allow users to select CNY tiers, purchase codes externally, and redeem on the same page'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={isSaving}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />

                {cnyEnabled ? (
                  <div className='space-y-5 border-t pt-4'>
                    <SettingsFormGrid>
                      <FormField
                        control={form.control}
                        name='cny_exchange_rate'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>
                              {t('CNY Exchange Rate (CNY per $1.00 Credit)')}
                            </FormLabel>
                            <FormControl>
                              <Input
                                {...field}
                                disabled={isSaving}
                                placeholder='6.7'
                              />
                            </FormControl>
                            <FormDescription>
                              {t('Default 6.7 means ¥6.70 = $1.00 site credit')}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />

                      <FormField
                        control={form.control}
                        name='cny_shop_url'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>
                              {t('Global Liandong Shop URL')}
                            </FormLabel>
                            <FormControl>
                              <Input
                                {...field}
                                disabled={isSaving}
                                placeholder='https://...'
                              />
                            </FormControl>
                            <FormDescription>
                              {t(
                                'Default card shop URL used when a tier does not specify its own link'
                              )}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    </SettingsFormGrid>

                    <AcePayCnyTiersEditor
                      form={form}
                      disabled={isSaving}
                      complianceConfirmed={effectiveCompliance}
                    />
                  </div>
                ) : null}
              </TitledCard>
            </SettingsFormGridItem>

            {/* Crypto Direct Recharge Section */}
            <SettingsFormGridItem span='full'>
              <TitledCard
                title={t('USDT / USDC Multi-Chain Direct Recharge')}
                description={t(
                  'Fixed public wallet addresses with 4-decimal unique identification tails across Ethereum, BNB Smart Chain, and Solana'
                )}
                icon={<Wallet className='size-4' />}
                iconTone='info'
                disableHoverEffect
                contentClassName='space-y-5'
              >
                <FormField
                  control={form.control}
                  name='crypto_enabled'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>
                          {t('Enable USDT / USDC Recharge Tab')}
                        </FormLabel>
                        <FormDescription>
                          {t(
                            'Allow users to recharge directly via on-chain USDC or USDT transfers'
                          )}
                        </FormDescription>
                      </SettingsSwitchContent>
                      <FormControl>
                        <Switch
                          checked={field.value}
                          onCheckedChange={field.onChange}
                          disabled={isSaving}
                        />
                      </FormControl>
                    </SettingsSwitchItem>
                  )}
                />

                {cryptoEnabled ? (
                  <div className='space-y-5 border-t pt-4'>
                    <SettingsFormGrid>
                      <FormField
                        control={form.control}
                        name='crypto_usd_rate'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>
                              {t(
                                'Crypto Credit Rate ($ Credit per 1 USDT/USDC)'
                              )}
                            </FormLabel>
                            <FormControl>
                              <Input
                                {...field}
                                disabled={isSaving}
                                placeholder='1'
                              />
                            </FormControl>
                            <FormDescription>
                              {t(
                                'Default 1 means 1 USDC/USDT = $1.00 site credit'
                              )}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />

                      <FormField
                        control={form.control}
                        name='order_expire_seconds'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>
                              {t('Order Expiration Window (Seconds)')}
                            </FormLabel>
                            <FormControl>
                              <Input
                                type='number'
                                min={60}
                                max={86400}
                                disabled={isSaving}
                                {...safeNumberFieldProps(field)}
                              />
                            </FormControl>
                            <FormDescription>
                              {t(
                                'Default 1800 seconds (30 minutes). Valid range: 60–86400.'
                              )}
                            </FormDescription>
                            <FormMessage />
                          </FormItem>
                        )}
                      />

                      <FormField
                        control={form.control}
                        name='crypto_min_amount'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>
                              {t('Minimum Recharge Amount (USDC/USDT)')}
                            </FormLabel>
                            <FormControl>
                              <Input
                                type='number'
                                min={1}
                                disabled={isSaving}
                                {...safeNumberFieldProps(field)}
                              />
                            </FormControl>
                            <FormMessage />
                          </FormItem>
                        )}
                      />

                      <FormField
                        control={form.control}
                        name='crypto_max_amount'
                        render={({ field }) => (
                          <FormItem>
                            <FormLabel>
                              {t('Maximum Recharge Amount (USDC/USDT)')}
                            </FormLabel>
                            <FormControl>
                              <Input
                                type='number'
                                min={1}
                                disabled={isSaving}
                                {...safeNumberFieldProps(field)}
                              />
                            </FormControl>
                            <FormMessage />
                          </FormItem>
                        )}
                      />
                    </SettingsFormGrid>

                    <FormField
                      control={form.control}
                      name='crypto_credit_tail'
                      render={({ field }) => (
                        <SettingsSwitchItem className='bg-background/50 rounded-lg border px-3'>
                          <SettingsSwitchContent>
                            <FormLabel>
                              {t(
                                'Credit 4-Decimal Identification Tail to User'
                              )}
                            </FormLabel>
                            <FormDescription>
                              {t(
                                'When enabled, the 4-decimal suffix paid by the user (e.g. 0.0128) is also converted and credited to their balance'
                              )}
                            </FormDescription>
                          </SettingsSwitchContent>
                          <FormControl>
                            <Switch
                              checked={field.value}
                              onCheckedChange={field.onChange}
                              disabled={isSaving}
                            />
                          </FormControl>
                        </SettingsSwitchItem>
                      )}
                    />

                    <AcePayCryptoPresetsEditor
                      value={cryptoPresets ?? []}
                      onChange={(next) =>
                        form.setValue('crypto_presets', next, {
                          shouldDirty: true,
                        })
                      }
                      disabled={isSaving}
                    />

                    <div className='space-y-3 border-t pt-4'>
                      <div className='text-sm font-semibold'>
                        {t('Blockchain Networks (Ethereum / BSC / Solana)')}
                      </div>
                      <div className='space-y-3'>
                        {ACE_PAY_ADMIN_CHAIN_CONFIGS.map((chainMeta) => (
                          <AcePayChainConfigCard
                            key={chainMeta.chain}
                            form={form}
                            meta={chainMeta}
                            disabled={isSaving}
                          />
                        ))}
                      </div>
                    </div>
                  </div>
                ) : null}
              </TitledCard>
            </SettingsFormGridItem>
          </SettingsForm>
        </Form>
      ) : null}

      <AcePayAdminOrdersCard complianceConfirmed={effectiveCompliance} />
    </SettingsSection>
  )
}
