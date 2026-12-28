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
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  Coins,
  Loader2,
  RefreshCw,
  Search,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { CopyButton } from '@/components/copy-button'
import { Dialog } from '@/components/dialog'
import { EmptyState } from '@/components/empty-state'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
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
import { Textarea } from '@/components/ui/textarea'
import { TitledCard } from '@/components/ui/titled-card'
import { formatTimestampToDate } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'

import {
  ACE_PAY_SUPPORTED_CHAINS,
  getAcePayChainDisplayName,
  getAcePayOrderStatusMeta,
} from '../constants'
import {
  useAcePayAdminOrders,
  useManualCompleteAcePayOrder,
} from '../hooks/use-ace-pay'
import type { AcePayCryptoOrder } from '../types'

interface AcePayAdminOrdersCardProps {
  complianceConfirmed: boolean
}

export function AcePayAdminOrdersCard(props: AcePayAdminOrdersCardProps) {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const [pageSize] = useState(20)
  const [keywordInput, setKeywordInput] = useState('')
  const [appliedKeyword, setAppliedKeyword] = useState('')
  const [statusFilter, setStatusFilter] = useState('all')
  const [chainFilter, setChainFilter] = useState('all')

  const [completingOrder, setCompletingOrder] =
    useState<AcePayCryptoOrder | null>(null)
  const [manualTxHash, setManualTxHash] = useState('')
  const [manualNote, setManualNote] = useState('')

  const ordersQuery = useAcePayAdminOrders({
    p: page,
    page_size: pageSize,
    keyword: appliedKeyword,
    status: statusFilter === 'all' ? '' : statusFilter,
    chain: chainFilter === 'all' ? '' : chainFilter,
  })
  const completeMutation = useManualCompleteAcePayOrder()

  const items = ordersQuery.data?.items ?? []
  const total = ordersQuery.data?.total ?? 0
  const totalPages = Math.max(1, Math.ceil(total / pageSize))

  const statusOptions = [
    { value: 'all', label: t('All Status') },
    { value: 'pending', label: t('Pending Payment') },
    { value: 'success', label: t('Completed') },
    { value: 'manual', label: t('Manually Completed') },
    { value: 'expired', label: t('Expired') },
    { value: 'cancelled', label: t('Cancelled') },
  ]

  const chainOptions = [
    { value: 'all', label: t('All Networks') },
    ...ACE_PAY_SUPPORTED_CHAINS.map((item) => ({
      value: item.chain,
      label: item.name,
    })),
  ]

  const handleSearchSubmit = () => {
    setAppliedKeyword(keywordInput.trim())
    setPage(1)
  }

  const openManualComplete = (order: AcePayCryptoOrder) => {
    setCompletingOrder(order)
    setManualTxHash(order.tx_hash ?? '')
    setManualNote('')
  }

  const handleConfirmManualComplete = async () => {
    if (!completingOrder) return
    try {
      await completeMutation.mutateAsync({
        tradeNo: completingOrder.trade_no,
        payload: {
          tx_hash: manualTxHash.trim() || undefined,
          note: manualNote.trim() || undefined,
        },
      })
      toast.success(
        t('Order {{tradeNo}} manually completed and credited', {
          tradeNo: completingOrder.trade_no,
        })
      )
      setCompletingOrder(null)
      setManualTxHash('')
      setManualNote('')
    } catch (error) {
      handleServerError(error, t('Failed to manually complete order'))
    }
  }

  return (
    <>
      <TitledCard
        title={t('AcePay Crypto Orders')}
        description={t(
          'Inspect on-chain USDT / USDC recharge orders and perform manual order completion when necessary'
        )}
        icon={<Coins className='size-4' />}
        iconTone='info'
        disableHoverEffect
        action={
          <Button
            type='button'
            variant='outline'
            size='sm'
            disabled={ordersQuery.isFetching}
            onClick={() => void ordersQuery.refetch()}
          >
            <RefreshCw
              className={
                ordersQuery.isFetching ? 'size-3.5 animate-spin' : 'size-3.5'
              }
            />
            {t('Refresh')}
          </Button>
        }
        contentClassName='space-y-4'
      >
        <div className='flex flex-col gap-2 sm:flex-row sm:items-center'>
          <div className='relative flex-1'>
            <Search
              className='text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2'
              aria-hidden='true'
            />
            <Input
              value={keywordInput}
              onChange={(event) => setKeywordInput(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault()
                  handleSearchSubmit()
                }
              }}
              placeholder={t(
                'Search order no., user ID, address, or tx hash...'
              )}
              className='h-9 pl-9'
            />
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Button
              type='button'
              variant='secondary'
              size='sm'
              className='h-9'
              onClick={handleSearchSubmit}
            >
              {t('Search')}
            </Button>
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
                className='h-9 w-40'
                aria-label={t('Filter by status')}
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {statusOptions.map((opt) => (
                    <SelectItem key={opt.value} value={opt.value}>
                      {opt.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>

            <Select
              items={chainOptions}
              value={chainFilter}
              onValueChange={(value) => {
                if (value !== null) {
                  setChainFilter(value)
                  setPage(1)
                }
              }}
            >
              <SelectTrigger
                className='h-9 w-40'
                aria-label={t('Filter by network')}
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {chainOptions.map((opt) => (
                    <SelectItem key={opt.value} value={opt.value}>
                      {opt.label}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </div>
        </div>

        {ordersQuery.isLoading ? (
          <div className='space-y-3'>
            {['row-1', 'row-2', 'row-3'].map((key) => (
              <div key={key} className='rounded-lg border p-3.5'>
                <Skeleton className='h-4 w-56' />
                <Skeleton className='mt-2 h-4 w-full' />
              </div>
            ))}
          </div>
        ) : null}

        {!ordersQuery.isLoading && items.length === 0 ? (
          <EmptyState
            icon={Coins}
            title={t('No AcePay orders found')}
            description={t(
              'Matching crypto recharge orders will be listed here'
            )}
            className='min-h-[180px]'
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
              const canManualComplete =
                props.complianceConfirmed &&
                order.status !== 'success' &&
                order.status !== 'manual'

              return (
                <div
                  key={order.trade_no}
                  className='hover:bg-muted/20 rounded-lg border p-3.5 transition-colors'
                >
                  <div className='flex flex-wrap items-start justify-between gap-2'>
                    <div className='min-w-0 space-y-1'>
                      <div className='flex flex-wrap items-center gap-2'>
                        <code className='font-mono text-sm font-semibold'>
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
                        {order.user_id != null ? (
                          <StatusBadge
                            label={`${t('User ID')}: ${order.user_id}`}
                            variant='neutral'
                            size='sm'
                            copyText={String(order.user_id)}
                          />
                        ) : null}
                      </div>
                      <div className='text-muted-foreground text-xs'>
                        {formatTimestampToDate(order.created_at)}
                      </div>
                    </div>

                    <div className='flex items-center gap-2'>
                      <StatusBadge
                        label={t(statusMeta.labelKey)}
                        variant={statusMeta.variant}
                        showDot
                        copyable={false}
                      />
                      {canManualComplete ? (
                        <Button
                          type='button'
                          variant='outline'
                          size='xs'
                          onClick={() => openManualComplete(order)}
                        >
                          <CheckCircle2 className='size-3.5' />
                          {t('Manual Complete')}
                        </Button>
                      ) : null}
                    </div>
                  </div>

                  <div className='mt-3 grid grid-cols-2 gap-3 text-xs sm:grid-cols-4'>
                    <div>
                      <span className='text-muted-foreground'>
                        {t('Network & Token')}
                      </span>
                      <div className='text-foreground mt-0.5 font-medium'>
                        {order.token} · {chainName}
                      </div>
                    </div>
                    <div>
                      <span className='text-muted-foreground'>
                        {t('Exact Pay Amount')}
                      </span>
                      <div className='text-foreground mt-0.5 font-mono font-semibold tabular-nums'>
                        {order.pay_amount} {order.token}
                      </div>
                    </div>
                    <div>
                      <span className='text-muted-foreground'>
                        {t('Estimated Credit')}
                      </span>
                      <div className='text-foreground mt-0.5 font-mono font-semibold tabular-nums'>
                        ${order.estimated_usd}
                      </div>
                    </div>
                    <div className='min-w-0'>
                      <span className='text-muted-foreground'>
                        {t('Receiving Address')}
                      </span>
                      <div className='mt-0.5 flex items-center gap-1'>
                        <code className='text-foreground truncate font-mono'>
                          {order.to_address}
                        </code>
                        <CopyButton
                          value={order.to_address}
                          size='icon'
                          className='size-5'
                          iconClassName='size-3'
                          tooltip={t('Copy receiving address')}
                          aria-label={t('Copy receiving address')}
                        />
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
                        className='size-5'
                        iconClassName='size-3'
                        tooltip={t('Copy transaction hash')}
                        aria-label={t('Copy transaction hash')}
                      />
                    </div>
                  ) : null}
                </div>
              )
            })}
          </div>
        ) : null}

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
      </TitledCard>

      <Dialog
        open={Boolean(completingOrder)}
        onOpenChange={(open) => {
          if (!open) setCompletingOrder(null)
        }}
        title={t('Manual Complete Order')}
        description={
          completingOrder
            ? t(
                'Confirm manual settlement for order {{tradeNo}} ({{amount}} {{token}} -> ${{usd}} credit)',
                {
                  tradeNo: completingOrder.trade_no,
                  amount: completingOrder.pay_amount,
                  token: completingOrder.token,
                  usd: completingOrder.estimated_usd,
                }
              )
            : undefined
        }
        contentClassName='sm:max-w-md'
        bodyClassName='space-y-4'
        footer={
          <>
            <Button
              type='button'
              variant='outline'
              disabled={completeMutation.isPending}
              onClick={() => setCompletingOrder(null)}
            >
              {t('Cancel')}
            </Button>
            <Button
              type='button'
              disabled={completeMutation.isPending}
              onClick={() => void handleConfirmManualComplete()}
            >
              {completeMutation.isPending ? (
                <Loader2 className='size-4 animate-spin' />
              ) : null}
              {t('Confirm & Credit Quota')}
            </Button>
          </>
        }
      >
        <div className='space-y-4'>
          <div className='space-y-1.5'>
            <Label htmlFor='ace-pay-manual-tx-hash'>
              {t('On-chain Tx Hash / Signature (Optional)')}
            </Label>
            <Input
              id='ace-pay-manual-tx-hash'
              value={manualTxHash}
              onChange={(event) => setManualTxHash(event.target.value)}
              placeholder={t('0x... or Solana transaction signature')}
              className='font-mono text-xs'
            />
          </div>
          <div className='space-y-1.5'>
            <Label htmlFor='ace-pay-manual-note'>
              {t('Audit Note (Optional)')}
            </Label>
            <Textarea
              id='ace-pay-manual-note'
              rows={3}
              value={manualNote}
              onChange={(event) => setManualNote(event.target.value)}
              placeholder={t(
                'Reason for manual completion (e.g., user transferred rounded amount)'
              )}
            />
          </div>
        </div>
      </Dialog>
    </>
  )
}
