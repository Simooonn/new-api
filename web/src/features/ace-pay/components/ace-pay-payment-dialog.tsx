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
  AlertTriangle,
  CheckCircle2,
  Clock,
  Loader2,
  RefreshCw,
  XCircle,
} from 'lucide-react'
import { QRCodeSVG } from 'qrcode.react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { StatusBadge } from '@/components/status-badge'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { handleServerError } from '@/lib/handle-server-error'

import {
  getAcePayChainDisplayName,
  getAcePayOrderStatusMeta,
} from '../constants'
import {
  useAcePayOrderPoll,
  useCancelAcePayCryptoOrder,
} from '../hooks/use-ace-pay'
import type { AcePayCryptoOrder } from '../types'
import { AcePayChainIcon, AcePayTokenIcon } from './ace-pay-icons'

interface AcePayPaymentDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  order: AcePayCryptoOrder | null
  onOrderChange?: (order: AcePayCryptoOrder | null) => void
  onPaymentSuccess?: (order: AcePayCryptoOrder) => void
  onOrderCancelled?: (tradeNo: string) => void
}

function formatRemainingTime(totalSeconds: number): string {
  const clamped = Math.max(0, Math.floor(totalSeconds))
  const minutes = Math.floor(clamped / 60)
  const seconds = clamped % 60
  return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`
}

function splitPayAmountParts(payAmount: string): {
  integerPart: string
  decimalPart: string
} {
  const dotIndex = payAmount.indexOf('.')
  if (dotIndex === -1) {
    return { integerPart: payAmount, decimalPart: '' }
  }
  return {
    integerPart: payAmount.slice(0, dotIndex),
    decimalPart: payAmount.slice(dotIndex),
  }
}

export function AcePayPaymentDialog(props: AcePayPaymentDialogProps) {
  const { t } = useTranslation()
  const [confirmCancelOpen, setConfirmCancelOpen] = useState(false)
  const [nowSeconds, setNowSeconds] = useState(() =>
    Math.floor(Date.now() / 1000)
  )
  const notifiedSuccessTradeNoRef = useRef<string | null>(null)
  const expiryRefetchedTradeNoRef = useRef<string | null>(null)

  const tradeNo = props.order?.trade_no ?? null
  const pollQuery = useAcePayOrderPoll(tradeNo, props.open)
  const cancelMutation = useCancelAcePayCryptoOrder()

  const activeOrder = useMemo(() => {
    if (pollQuery.data && pollQuery.data.trade_no === tradeNo) {
      return pollQuery.data
    }
    return props.order
  }, [pollQuery.data, props.order, tradeNo])

  const activeStatus = activeOrder?.status
  const activeServerNow = activeOrder?.server_now

  useEffect(() => {
    if (!props.open || activeStatus !== 'pending') return
    const offset = activeServerNow
      ? activeServerNow - Math.floor(Date.now() / 1000)
      : 0
    const tick = () => {
      setNowSeconds(Math.floor(Date.now() / 1000) + offset)
    }
    const immediateTimer = window.setTimeout(tick, 0)
    const intervalTimer = window.setInterval(tick, 1000)
    return () => {
      window.clearTimeout(immediateTimer)
      window.clearInterval(intervalTimer)
    }
  }, [props.open, activeStatus, activeServerNow])

  const onOrderChangeRef = useRef(props.onOrderChange)
  const onPaymentSuccessRef = useRef(props.onPaymentSuccess)

  useEffect(() => {
    onOrderChangeRef.current = props.onOrderChange
    onPaymentSuccessRef.current = props.onPaymentSuccess
  }, [props.onOrderChange, props.onPaymentSuccess])

  useEffect(() => {
    if (!pollQuery.data || !tradeNo || pollQuery.data.trade_no !== tradeNo) {
      return
    }
    onOrderChangeRef.current?.(pollQuery.data)

    const isCompleted =
      pollQuery.data.status === 'success' || pollQuery.data.status === 'manual'
    if (
      isCompleted &&
      notifiedSuccessTradeNoRef.current !== pollQuery.data.trade_no
    ) {
      notifiedSuccessTradeNoRef.current = pollQuery.data.trade_no
      toast.success(t('Crypto recharge confirmed! Balance has been updated.'))
      onPaymentSuccessRef.current?.(pollQuery.data)
    }
  }, [pollQuery.data, tradeNo, t])

  const remainingSeconds = activeOrder
    ? Math.max(0, activeOrder.expires_at - nowSeconds)
    : 0

  useEffect(() => {
    if (
      props.open &&
      activeOrder &&
      activeOrder.status === 'pending' &&
      remainingSeconds === 0 &&
      expiryRefetchedTradeNoRef.current !== activeOrder.trade_no
    ) {
      expiryRefetchedTradeNoRef.current = activeOrder.trade_no
      void pollQuery.refetch()
    }
  }, [props.open, activeOrder, remainingSeconds, pollQuery])

  if (!activeOrder) {
    return null
  }

  const chainName = getAcePayChainDisplayName(
    activeOrder.chain,
    activeOrder.chain_name
  )
  const isCompleted =
    activeOrder.status === 'success' || activeOrder.status === 'manual'
  const isPending = activeOrder.status === 'pending' && remainingSeconds > 0
  const isCountdownExpired =
    activeOrder.status === 'expired' ||
    (activeOrder.status === 'pending' && remainingSeconds === 0)
  const isCancelled = activeOrder.status === 'cancelled'
  const statusMeta = getAcePayOrderStatusMeta(
    isCountdownExpired && activeOrder.status === 'pending'
      ? 'expired'
      : activeOrder.status
  )
  const amountParts = splitPayAmountParts(activeOrder.pay_amount)
  const qrValue = activeOrder.qr_content?.trim() || activeOrder.to_address

  const handleConfirmCancel = async () => {
    try {
      await cancelMutation.mutateAsync(activeOrder.trade_no)
      setConfirmCancelOpen(false)
      toast.success(t('Order cancelled. You can place a new order now.'))
      props.onOrderCancelled?.(activeOrder.trade_no)
      props.onOpenChange(false)
    } catch (error) {
      handleServerError(error, t('Failed to cancel order'))
    }
  }

  return (
    <>
      <Dialog
        open={props.open}
        onOpenChange={props.onOpenChange}
        title={t('Crypto Payment Details')}
        description={t('Order {{tradeNo}}', { tradeNo: activeOrder.trade_no })}
        contentClassName='sm:max-w-xl'
        bodyClassName='space-y-4'
        footer={
          <div className='flex w-full flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between'>
            <div>
              {activeOrder.status === 'pending' ? (
                <Button
                  type='button'
                  variant='destructive'
                  size='sm'
                  disabled={cancelMutation.isPending}
                  onClick={() => setConfirmCancelOpen(true)}
                >
                  {t('Cancel & Re-order')}
                </Button>
              ) : null}
            </div>
            <div className='flex items-center justify-end gap-2'>
              {activeOrder.status === 'pending' ? (
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  disabled={pollQuery.isFetching}
                  onClick={() => void pollQuery.refetch()}
                >
                  <RefreshCw
                    className={
                      pollQuery.isFetching
                        ? 'size-3.5 animate-spin'
                        : 'size-3.5'
                    }
                  />
                  {t('Refresh Status')}
                </Button>
              ) : null}
              <Button
                type='button'
                variant={isCompleted ? 'default' : 'outline'}
                size='sm'
                onClick={() => props.onOpenChange(false)}
              >
                {isCompleted ? t('Done') : t('Close')}
              </Button>
            </div>
          </div>
        }
      >
        <div className='bg-muted/30 flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3.5 py-2.5'>
          <div className='flex items-center gap-2'>
            <AcePayTokenIcon token={activeOrder.token} className='size-5' />
            <span className='font-medium'>{activeOrder.token}</span>
            <span className='text-muted-foreground'>·</span>
            <AcePayChainIcon chain={activeOrder.chain} className='size-5' />
            <span className='font-medium'>{chainName}</span>
          </div>
          <div className='flex items-center gap-2.5'>
            {isPending ? (
              <span
                className='inline-flex items-center gap-1 font-mono text-xs font-semibold text-amber-600 tabular-nums dark:text-amber-400'
                aria-label={t('Remaining valid time')}
              >
                <Clock className='size-3.5' aria-hidden='true' />
                {formatRemainingTime(remainingSeconds)}
              </span>
            ) : null}
            <StatusBadge
              label={t(statusMeta.labelKey)}
              variant={statusMeta.variant}
              showDot
              copyable={false}
            />
          </div>
        </div>

        {isCompleted ? (
          <Alert className='border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'>
            <CheckCircle2 className='size-4' />
            <AlertTitle>{t('Payment Confirmed')}</AlertTitle>
            <AlertDescription className='text-emerald-700/90 dark:text-emerald-300/90'>
              {t(
                'Received {{amount}} {{token}}. ${{usd}} site credit has been added to your wallet.',
                {
                  amount: activeOrder.pay_amount,
                  token: activeOrder.token,
                  usd: activeOrder.estimated_usd,
                }
              )}
            </AlertDescription>
          </Alert>
        ) : null}

        {isCountdownExpired && !isCompleted ? (
          <Alert variant='destructive'>
            <XCircle className='size-4' />
            <AlertTitle>{t('Order Expired')}</AlertTitle>
            <AlertDescription>
              {t(
                'This payment window has expired. Do not transfer to this order; please create a new order.'
              )}
            </AlertDescription>
          </Alert>
        ) : null}

        {isCancelled ? (
          <Alert>
            <XCircle className='size-4' />
            <AlertTitle>{t('Order Cancelled')}</AlertTitle>
            <AlertDescription>
              {t(
                'This order has been cancelled. Please place a new order to pay.'
              )}
            </AlertDescription>
          </Alert>
        ) : null}

        <div className='rounded-xl border border-amber-500/30 bg-amber-500/5 p-4'>
          <div className='flex items-center justify-between gap-2'>
            <span className='text-muted-foreground text-xs font-medium'>
              {t('Exact Amount Due (4-decimal identification tail)')}
            </span>
            <span className='text-muted-foreground text-xs'>
              {t('Est. Credit: ${{usd}}', { usd: activeOrder.estimated_usd })}
            </span>
          </div>
          <div className='mt-2 flex flex-wrap items-center justify-between gap-3'>
            <div
              className='flex items-baseline gap-1.5 font-mono text-2xl font-bold tracking-tight tabular-nums sm:text-3xl'
              data-testid='ace-pay-exact-amount'
            >
              <span>{amountParts.integerPart}</span>
              {amountParts.decimalPart ? (
                <span className='rounded bg-amber-500/20 px-1 text-amber-600 dark:text-amber-300'>
                  {amountParts.decimalPart}
                </span>
              ) : null}
              <span className='text-muted-foreground ml-1 text-base font-semibold'>
                {activeOrder.token}
              </span>
            </div>
            <CopyButton
              value={activeOrder.pay_amount}
              variant='outline'
              size='sm'
              iconClassName='mr-1.5 size-3.5'
              tooltip={t('Copy exact payment amount')}
              aria-label={t('Copy exact payment amount')}
            >
              {t('Copy Amount')}
            </CopyButton>
          </div>
          <p className='mt-2 text-xs font-medium text-amber-700 dark:text-amber-300'>
            {t(
              'Transfer the exact amount {{amount}} {{token}} after exchange withdrawal fees. Rounding will prevent automatic credit.',
              {
                amount: activeOrder.pay_amount,
                token: activeOrder.token,
              }
            )}
          </p>
        </div>

        <Alert className='bg-muted/30 border-amber-500/30'>
          <AlertTriangle className='size-4 text-amber-500' />
          <AlertDescription className='text-xs'>
            {t(
              'Please transfer strictly via {{chain}} network. Sending via any other network may result in permanent asset loss.',
              { chain: chainName }
            )}
          </AlertDescription>
        </Alert>

        {!isCancelled && !isCountdownExpired ? (
          <div className='grid gap-4 rounded-xl border p-4 sm:grid-cols-[auto_minmax(0,1fr)] sm:items-center'>
            {qrValue ? (
              <div className='mx-auto flex items-center justify-center rounded-xl bg-white p-3 shadow-xs'>
                <QRCodeSVG value={qrValue} size={148} level='M' />
              </div>
            ) : null}
            <div className='min-w-0 space-y-3'>
              <div className='space-y-1.5'>
                <div className='text-muted-foreground text-xs font-medium'>
                  {t('Receiving Wallet Address ({{chain}})', {
                    chain: chainName,
                  })}
                </div>
                <div className='bg-muted/40 flex items-center gap-2 rounded-lg border p-2.5'>
                  <code
                    className='text-foreground min-w-0 flex-1 font-mono text-xs break-all'
                    data-testid='ace-pay-to-address'
                  >
                    {activeOrder.to_address}
                  </code>
                  <CopyButton
                    value={activeOrder.to_address}
                    variant='ghost'
                    size='icon'
                    tooltip={t('Copy receiving address')}
                    aria-label={t('Copy receiving address')}
                  />
                </div>
              </div>

              {activeOrder.status === 'pending' ? (
                <div className='text-muted-foreground flex items-center gap-2 text-xs'>
                  <Loader2
                    className='text-primary size-3.5 shrink-0 animate-spin'
                    aria-hidden='true'
                  />
                  <span>
                    {t(
                      'Automatically checking on-chain confirmations every 5 seconds...'
                    )}
                  </span>
                </div>
              ) : null}
            </div>
          </div>
        ) : null}
      </Dialog>

      <ConfirmDialog
        open={confirmCancelOpen}
        onOpenChange={setConfirmCancelOpen}
        title={t('Cancel Pending Order?')}
        desc={t(
          'Only cancel if you have not sent any funds yet. If you have already initiated a withdrawal, keep this order open so it can be matched automatically.'
        )}
        confirmText={t('Confirm Cancel')}
        destructive
        isLoading={cancelMutation.isPending}
        handleConfirm={() => void handleConfirmCancel()}
      />
    </>
  )
}
