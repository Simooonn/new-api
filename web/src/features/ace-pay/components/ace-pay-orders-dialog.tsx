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
import { ChevronLeft, ChevronRight, Coins, Eye } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import {
  getAcePayChainDisplayName,
  getAcePayOrderStatusMeta,
} from '../constants'
import {
  useAcePayCryptoOrders,
  useCancelAcePayCryptoOrder,
} from '../hooks/use-ace-pay'
import type { AcePayCryptoOrder } from '../types'

interface AcePayOrdersDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSelectOrder: (order: AcePayCryptoOrder) => void
  onOrderCancelled?: (tradeNo: string) => void
}

export function AcePayOrdersDialog(props: AcePayOrdersDialogProps) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const [pageSize] = useState(10)
  const [statusFilter, setStatusFilter] = useState('all')
  const [cancellingTradeNo, setCancellingTradeNo] = useState<string | null>(
    null
  )

  const ordersQuery = useAcePayCryptoOrders(
    {
      p: page,
      page_size: pageSize,
      status: statusFilter === 'all' ? '' : statusFilter,
    },
    props.open
  )
  const cancelMutation = useCancelAcePayCryptoOrder()

  const items = ordersQuery.data?.items ?? []
  const total = ordersQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  const statusOptions = [
    { value: 'all', label: t('All Status') },
    { value: 'pending', label: t('Pending Payment') },
    { value: 'success', label: t('Completed') },
    { value: 'expired', label: t('Expired') },
    { value: 'cancelled', label: t('Cancelled') },
  ]

  const handleConfirmCancel = async () => {
    if (!cancellingTradeNo) return
    try {
      await cancelMutation.mutateAsync(cancellingTradeNo)
      toast.success(t('Order cancelled'))
      props.onOrderCancelled?.(cancellingTradeNo)
      setCancellingTradeNo(null)
    } catch (error) {
      handleServerError(error, t('Failed to cancel order'))
    }
  }

  return (
    <>
      <Dialog
        open={props.open}
        onOpenChange={props.onOpenChange}
        title={t('Crypto Orders')}
        description={t(
          'View your USDT / USDC recharge orders and on-chain confirmation status'
        )}
        contentClassName='sm:max-w-3xl'
        bodyClassName='space-y-3'
      >
        <div className='flex items-center justify-between gap-2'>
          <Select
            items={statusOptions}
            value={statusFilter}
            onValueChange={(value) => {
              if (value !== null) {
                setStatusFilter(value)
                setPage(1)
              }
            }}
          >
            <SelectTrigger
              className='h-9 w-44'
              aria-label={t('Filter by status')}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {statusOptions.map((option) => (
                  <SelectItem key={option.value} value={option.value}>
                    {option.label}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>

          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={ordersQuery.isFetching}
            onClick={() => void ordersQuery.refetch()}
          >
            {t('Refresh')}
          </Button>
        </div>

        <div className='max-h-[min(56vh,520px)] space-y-3 overflow-y-auto pr-1'>
          {ordersQuery.isLoading ? (
            <div className='space-y-3'>
              {['skeleton-1', 'skeleton-2', 'skeleton-3'].map((key) => (
                <div key={key} className='rounded-lg border p-3.5'>
                  <div className='flex items-center justify-between'>
                    <Skeleton className='h-4 w-44' />
                    <Skeleton className='h-5 w-20' />
                  </div>
                  <div className='mt-3 grid grid-cols-3 gap-3'>
                    <Skeleton className='h-4 w-full' />
                    <Skeleton className='h-4 w-full' />
                    <Skeleton className='h-4 w-full' />
                  </div>
                </div>
              ))}
            </div>
          ) : null}

          {!ordersQuery.isLoading && items.length === 0 ? (
            <EmptyState
              icon={Coins}
              title={t('No crypto orders yet')}
              description={t(
                'Your USDT and USDC recharge orders will appear here'
              )}
              className='min-h-[200px]'
            />
          ) : null}

          {!ordersQuery.isLoading && items.length > 0 ? (
            <div className='space-y-3'>
              {items.map((order) => {
                const statusMeta = getAcePayOrderStatusMeta(order.status)
                const chainName = getAcePayChainDisplayName(
                  order.chain,
                  order.chain_name
                )
                return (
                  <div
                    key={order.trade_no}
                    className='hover:bg-muted/20 rounded-lg border p-3.5 transition-colors'
                  >
                    <div className='flex flex-wrap items-start justify-between gap-2'>
                      <div className='min-w-0 space-y-1'>
                        <div className='flex items-center gap-1.5'>
                          <code className='truncate font-mono text-sm font-medium'>
                            {order.trade_no}
                          </code>
                          <CopyButton
                            value={order.trade_no}
                            size='icon'
                            className='size-6'
                            iconClassName='size-3.5'
                            tooltip={t('Copy order number')}
                            aria-label={t('Copy order number')}
                          />
                        </div>
                        <div className='text-muted-foreground text-xs'>
                          {formatTimestampToDate(order.created_at)}
                        </div>
                      </div>
                      <StatusBadge
                        label={t(statusMeta.labelKey)}
                        variant={statusMeta.variant}
                        showDot
                        copyable={false}
                      />
                    </div>

                    <div className='mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3'>
                      <div className='space-y-0.5'>
                        <Label className='text-muted-foreground text-xs'>
                          {t('Network & Token')}
                        </Label>
                        <div className='text-sm font-medium'>
                          {order.token} · {chainName}
                        </div>
                      </div>
                      <div className='space-y-0.5'>
                        <Label className='text-muted-foreground text-xs'>
                          {t('Exact Pay Amount')}
                        </Label>
                        <div className='font-mono text-sm font-semibold tabular-nums'>
                          {order.pay_amount} {order.token}
                        </div>
                      </div>
                      <div className='space-y-0.5'>
                        <Label className='text-muted-foreground text-xs'>
                          {t('Estimated Credit')}
                        </Label>
                        <div className='font-mono text-sm font-semibold tabular-nums'>
                          ${order.estimated_usd}
                        </div>
                      </div>
                    </div>

                    {order.tx_hash ? (
                      <div className='bg-muted/40 mt-2.5 flex items-center gap-1.5 rounded px-2.5 py-1.5 text-xs'>
                        <span className='text-muted-foreground shrink-0'>
                          {t('Tx Hash')}:
                        </span>
                        <code className='min-w-0 flex-1 truncate font-mono'>
                          {order.tx_hash}
                        </code>
                        <CopyButton
                          value={order.tx_hash}
                          size='icon'
                          className='size-6'
                          iconClassName='size-3'
                          tooltip={t('Copy transaction hash')}
                          aria-label={t('Copy transaction hash')}
                        />
                      </div>
                    ) : null}

                    {order.status === 'pending' ? (
                      <div className='mt-3 flex items-center justify-end gap-2 border-t pt-2.5'>
                        <Button
                          type='button'
                          variant='ghost'
                          size='sm'
                          onClick={() => setCancellingTradeNo(order.trade_no)}
                        >
                          {t('Cancel Order')}
                        </Button>
                        <Button
                          type='button'
                          variant='outline'
                          size='sm'
                          onClick={() => {
                            props.onOpenChange(false)
                            props.onSelectOrder(order)
                          }}
                        >
                          <Eye className='size-3.5' />
                          {t('View Payment Info')}
                        </Button>
                      </div>
                    ) : null}
                  </div>
                )
              })}
            </div>
          ) : null}
        </div>

        {!ordersQuery.isLoading && total > 0 ? (
          <div className='flex items-center justify-between border-t pt-3'>
            <div className='text-muted-foreground text-xs'>
              {t('Showing')} {(page - 1) * pageSize + 1}-
              {Math.min(page * pageSize, total)} {t('of')} {total}
            </div>
            <div className='flex items-center gap-2'>
              <Button
                type='button'
                variant='outline'
                size='sm'
                className='size-8 p-0'
                disabled={page <= 1}
                aria-label={t('Previous page')}
                onClick={() => setPage((p) => Math.max(1, p - 1))}
              >
                <ChevronLeft className='size-4' />
              </Button>
              <span className='text-muted-foreground font-mono text-xs tabular-nums'>
                {page} / {totalPages}
              </span>
              <Button
                type='button'
                variant='outline'
                size='sm'
                className='size-8 p-0'
                disabled={page >= totalPages}
                aria-label={t('Next page')}
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
              >
                <ChevronRight className='size-4' />
              </Button>
            </div>
          </div>
        ) : null}
      </Dialog>

      <ConfirmDialog
        open={Boolean(cancellingTradeNo)}
        onOpenChange={(open) => {
          if (!open) setCancellingTradeNo(null)
        }}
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
