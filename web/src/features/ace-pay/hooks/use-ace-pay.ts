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
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import {
  batchCreateAcePayCnyRedemptions,
  cancelAcePayCryptoOrder,
  createAcePayCryptoOrder,
  getAcePayAdminConfig,
  getAcePayAdminOrders,
  getAcePayCryptoOrderDetail,
  getAcePayCryptoOrders,
  getAcePayInfo,
  manualCompleteAcePayAdminOrder,
  updateAcePayAdminConfig,
} from '../api'
import { ACE_PAY_POLL_INTERVAL_MS, ACE_PAY_QUERY_KEYS } from '../constants'
import type {
  AcePayAdminConfig,
  AcePayAdminOrdersQuery,
  AcePayBatchRedemptionRequest,
  AcePayManualCompleteRequest,
  AcePayOrdersQuery,
  CreateAcePayCryptoOrderRequest,
} from '../types'

export function useAcePayInfo() {
  return useQuery({
    queryKey: ACE_PAY_QUERY_KEYS.info(),
    queryFn: getAcePayInfo,
    retry: false,
    meta: { errorToast: false },
  })
}

export function useAcePayCryptoOrders(
  query: AcePayOrdersQuery,
  enabled = true
) {
  return useQuery({
    queryKey: ACE_PAY_QUERY_KEYS.orders(query as Record<string, unknown>),
    queryFn: () => getAcePayCryptoOrders(query),
    enabled,
  })
}

export function useAcePayOrderPoll(tradeNo: string | null, enabled: boolean) {
  return useQuery({
    queryKey: ACE_PAY_QUERY_KEYS.orderDetail(tradeNo ?? ''),
    queryFn: () => getAcePayCryptoOrderDetail(tradeNo ?? ''),
    enabled: Boolean(tradeNo) && enabled,
    refetchInterval: (query) => {
      const status = query.state.data?.status
      if (status && status !== 'pending') {
        return false
      }
      return ACE_PAY_POLL_INTERVAL_MS
    },
    meta: { errorToast: false },
  })
}

export function useCreateAcePayCryptoOrder() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: CreateAcePayCryptoOrderRequest) =>
      createAcePayCryptoOrder(payload),
    onSuccess: (order) => {
      queryClient.setQueryData(
        ACE_PAY_QUERY_KEYS.orderDetail(order.trade_no),
        order
      )
      void queryClient.invalidateQueries({
        queryKey: ['ace-pay', 'orders'],
      })
    },
  })
}

export function useCancelAcePayCryptoOrder() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (tradeNo: string) => cancelAcePayCryptoOrder(tradeNo),
    onSuccess: (_data, tradeNo) => {
      void queryClient.invalidateQueries({
        queryKey: ACE_PAY_QUERY_KEYS.orderDetail(tradeNo),
      })
      void queryClient.invalidateQueries({
        queryKey: ['ace-pay', 'orders'],
      })
    },
  })
}

export function useAcePayAdminConfig(enabled = true) {
  return useQuery({
    queryKey: ACE_PAY_QUERY_KEYS.adminConfig(),
    queryFn: getAcePayAdminConfig,
    enabled,
  })
}

export function useUpdateAcePayAdminConfig() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: AcePayAdminConfig) =>
      updateAcePayAdminConfig(payload),
    onSuccess: (saved) => {
      queryClient.setQueryData(ACE_PAY_QUERY_KEYS.adminConfig(), saved)
      void queryClient.invalidateQueries({
        queryKey: ACE_PAY_QUERY_KEYS.info(),
      })
    },
  })
}

export function useAcePayAdminOrders(
  query: AcePayAdminOrdersQuery,
  enabled = true
) {
  return useQuery({
    queryKey: ACE_PAY_QUERY_KEYS.adminOrders(query as Record<string, unknown>),
    queryFn: () => getAcePayAdminOrders(query),
    enabled,
  })
}

export function useManualCompleteAcePayOrder() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (params: {
      tradeNo: string
      payload: AcePayManualCompleteRequest
    }) => manualCompleteAcePayAdminOrder(params.tradeNo, params.payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: ['ace-pay', 'admin-orders'],
      })
      void queryClient.invalidateQueries({
        queryKey: ['ace-pay', 'orders'],
      })
    },
  })
}

export function useBatchCreateAcePayCnyRedemptions() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: AcePayBatchRedemptionRequest) =>
      batchCreateAcePayCnyRedemptions(payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: ['redemptions'],
      })
    },
  })
}
