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
import { ChevronRight, Coins, Receipt } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { handleServerError } from '@/lib/handle-server-error'

import { ACE_PAY_SUPPORTED_CHAINS, ACE_PAY_TOKENS } from '../constants'
import { useCreateAcePayCryptoOrder } from '../hooks/use-ace-pay'
import type {
  AcePayChainCode,
  AcePayCryptoOrder,
  AcePayInfo,
  AcePayTokenSymbol,
} from '../types'
import { AcePayCnyTab } from './ace-pay-cny-tab'
import { AcePayCryptoTab } from './ace-pay-crypto-tab'
import { AcePayOrdersDialog } from './ace-pay-orders-dialog'
import { AcePayPaymentDialog } from './ace-pay-payment-dialog'

type AcePayTabValue = 'cny' | 'crypto'

export interface AcePayRechargeCardProps {
  info: AcePayInfo
  onRechargeSuccess?: () => void
  onOpenBilling?: () => void
}

function pickInitialTab(info: AcePayInfo): AcePayTabValue {
  if (info.cny.enabled || info.cny.enable_redemption) {
    return 'cny'
  }
  if (info.crypto.enabled) {
    return 'crypto'
  }
  return 'cny'
}

function pickInitialToken(info: AcePayInfo): AcePayTokenSymbol {
  const first = info.crypto.tokens?.[0]
  if (first && ACE_PAY_TOKENS.includes(first)) {
    return first
  }
  return 'USDC'
}

function pickInitialChain(
  info: AcePayInfo,
  token: AcePayTokenSymbol
): AcePayChainCode | null {
  for (const supported of ACE_PAY_SUPPORTED_CHAINS) {
    const chainInfo = info.crypto.chains?.find(
      (item) => item.chain === supported.chain
    )
    if (
      chainInfo &&
      chainInfo.enabled !== false &&
      (!Array.isArray(chainInfo.tokens) ||
        chainInfo.tokens.length === 0 ||
        chainInfo.tokens.includes(token))
    ) {
      return supported.chain
    }
  }
  return null
}

export function AcePayRechargeCard(props: AcePayRechargeCardProps) {
  const { t } = useTranslation()
  const createOrderMutation = useCreateAcePayCryptoOrder()

  const [activeTab, setActiveTab] = useState<AcePayTabValue>(() =>
    pickInitialTab(props.info)
  )
  const [selectedCnyAmount, setSelectedCnyAmount] = useState<number | null>(
    () => props.info.cny.tiers?.[0]?.cny_amount ?? null
  )
  const [selectedToken, setSelectedToken] = useState<AcePayTokenSymbol>(() =>
    pickInitialToken(props.info)
  )
  const [selectedChain, setSelectedChain] = useState<AcePayChainCode | null>(
    () => pickInitialChain(props.info, pickInitialToken(props.info))
  )
  const [cryptoAmountInput, setCryptoAmountInput] = useState<string>(() => {
    const defaultPreset =
      props.info.crypto.presets?.[1] ?? props.info.crypto.presets?.[0] ?? 10
    return String(defaultPreset)
  })

  // Preserved across tab switches so in-flight crypto orders are never lost
  const [activeCryptoOrder, setActiveCryptoOrder] =
    useState<AcePayCryptoOrder | null>(null)
  const [paymentDialogOpen, setPaymentDialogOpen] = useState(false)
  const [ordersDialogOpen, setOrdersDialogOpen] = useState(false)

  const baseId = useId()
  const redemptionSectionId = `${baseId}-redemption-section`
  const redemptionInputId = `${baseId}-redemption-code`

  const showCnyTab =
    props.info.cny.enabled || props.info.cny.enable_redemption !== false
  const showCryptoTab = props.info.crypto.enabled

  let effectiveTab = activeTab
  if (effectiveTab === 'cny' && !showCnyTab && showCryptoTab) {
    effectiveTab = 'crypto'
  } else if (effectiveTab === 'crypto' && !showCryptoTab && showCnyTab) {
    effectiveTab = 'cny'
  }

  const handleTokenSelect = (token: AcePayTokenSymbol) => {
    setSelectedToken(token)
    const currentChainValid =
      selectedChain != null &&
      props.info.crypto.chains?.some(
        (item) =>
          item.chain === selectedChain &&
          item.enabled !== false &&
          (!Array.isArray(item.tokens) ||
            item.tokens.length === 0 ||
            item.tokens.includes(token))
      )
    if (!currentChainValid) {
      setSelectedChain(pickInitialChain(props.info, token))
    }
  }

  const focusRedemptionInput = () => {
    setActiveTab('cny')
    window.requestAnimationFrame(() => {
      const sectionEl = [
        ...document.querySelectorAll<HTMLElement>('[data-ace-pay-section]'),
      ].find((el) => el.dataset.acePaySection === redemptionSectionId)
      sectionEl?.scrollIntoView?.({
        behavior: 'smooth',
        block: 'center',
      })
      const inputEl = [
        ...document.querySelectorAll<HTMLElement>('[data-ace-pay-input]'),
      ].find((el) => el.dataset.acePayInput === redemptionInputId)
      inputEl?.focus()
    })
  }

  const handleCreateCryptoOrder = async () => {
    if (!selectedChain) return
    try {
      const created = await createOrderMutation.mutateAsync({
        token: selectedToken,
        chain: selectedChain,
        amount: cryptoAmountInput.trim(),
      })
      setActiveCryptoOrder(created)
      setPaymentDialogOpen(true)
    } catch (error) {
      handleServerError(error, t('Failed to create crypto recharge order'))
    }
  }

  const hasPendingCryptoOrder = useMemo(
    () => activeCryptoOrder?.status === 'pending',
    [activeCryptoOrder?.status]
  )

  if (!showCnyTab && !showCryptoTab) {
    return (
      <Alert>
        <AlertDescription>
          {t(
            'No recharge channels are currently enabled. Please contact the administrator.'
          )}
        </AlertDescription>
      </Alert>
    )
  }

  return (
    <>
      <div className='space-y-4'>
        <Tabs
          value={effectiveTab}
          onValueChange={(val) => {
            if (val === 'cny' || val === 'crypto') {
              setActiveTab(val)
            }
          }}
          className='gap-4'
        >
          <div className='flex flex-wrap items-center justify-between gap-3 border-b pb-2'>
            <TabsList variant='line' className='gap-4'>
              {showCnyTab ? (
                <TabsTrigger value='cny' className='px-1 text-sm sm:text-base'>
                  {t('CNY Payment')}
                </TabsTrigger>
              ) : null}
              {showCryptoTab ? (
                <TabsTrigger
                  value='crypto'
                  className='px-1 text-sm sm:text-base'
                >
                  {t('USDT / USDC Recharge')}
                </TabsTrigger>
              ) : null}
            </TabsList>

            <div className='flex flex-wrap items-center gap-2'>
              {showCnyTab && props.info.cny.enable_redemption !== false ? (
                <Button
                  type='button'
                  variant='ghost'
                  size='sm'
                  onClick={focusRedemptionInput}
                  className='text-muted-foreground hover:text-foreground'
                >
                  <span>{t('Have a redemption code')}</span>
                  <ChevronRight className='size-3.5' aria-hidden='true' />
                </Button>
              ) : null}

              {showCryptoTab ? (
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => setOrdersDialogOpen(true)}
                  className='gap-1.5'
                >
                  <Coins className='size-3.5' aria-hidden='true' />
                  <span>{t('Crypto Orders')}</span>
                  {hasPendingCryptoOrder ? (
                    <span
                      className='size-2 rounded-full bg-amber-500'
                      aria-hidden='true'
                    />
                  ) : null}
                </Button>
              ) : null}

              {props.onOpenBilling ? (
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={props.onOpenBilling}
                  className='gap-1.5'
                >
                  <Receipt className='size-3.5' aria-hidden='true' />
                  <span>{t('Order History')}</span>
                </Button>
              ) : null}
            </div>
          </div>

          {showCnyTab ? (
            <TabsContent value='cny'>
              <AcePayCnyTab
                cny={props.info.cny}
                selectedCnyAmount={selectedCnyAmount}
                onSelectCnyAmount={setSelectedCnyAmount}
                redemptionSectionId={redemptionSectionId}
                redemptionInputId={redemptionInputId}
                onRedeemSuccess={props.onRechargeSuccess}
              />
            </TabsContent>
          ) : null}

          {showCryptoTab ? (
            <TabsContent value='crypto'>
              <AcePayCryptoTab
                crypto={props.info.crypto}
                selectedToken={selectedToken}
                onSelectToken={handleTokenSelect}
                selectedChain={selectedChain}
                onSelectChain={setSelectedChain}
                amountInput={cryptoAmountInput}
                onAmountInputChange={setCryptoAmountInput}
                activeOrder={activeCryptoOrder}
                onReopenActiveOrder={() => setPaymentDialogOpen(true)}
                onSubmitOrder={() => void handleCreateCryptoOrder()}
                submitting={createOrderMutation.isPending}
              />
            </TabsContent>
          ) : null}
        </Tabs>
      </div>

      <AcePayPaymentDialog
        open={paymentDialogOpen}
        onOpenChange={setPaymentDialogOpen}
        order={activeCryptoOrder}
        onOrderChange={(updated) => setActiveCryptoOrder(updated)}
        onPaymentSuccess={() => {
          props.onRechargeSuccess?.()
        }}
        onOrderCancelled={(cancelledTradeNo) => {
          setActiveCryptoOrder((current) =>
            current?.trade_no === cancelledTradeNo ? null : current
          )
        }}
      />

      <AcePayOrdersDialog
        open={ordersDialogOpen}
        onOpenChange={setOrdersDialogOpen}
        onSelectOrder={(selected) => {
          setActiveCryptoOrder(selected)
          setPaymentDialogOpen(true)
        }}
        onOrderCancelled={(cancelledTradeNo) => {
          setActiveCryptoOrder((current) =>
            current?.trade_no === cancelledTradeNo ? null : current
          )
        }}
      />
    </>
  )
}
