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
import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  AcePayAdminConfig,
  AcePayAdminOrdersQuery,
  AcePayApiResponse,
  AcePayBatchRedemptionRequest,
  AcePayBatchRedemptionResult,
  AcePayCryptoOrder,
  AcePayInfo,
  AcePayManualCompleteRequest,
  AcePayOrdersQuery,
  AcePayPageInfo,
  CreateAcePayCryptoOrderRequest,
} from './types'

function normalizePageInfo<T>(
  raw: Partial<AcePayPageInfo<T>> | undefined,
  fallbackPage: number,
  fallbackPageSize: number
): AcePayPageInfo<T> {
  return {
    page: raw?.page ?? fallbackPage,
    page_size: raw?.page_size ?? fallbackPageSize,
    total: raw?.total ?? 0,
    items: Array.isArray(raw?.items) ? raw.items : [],
  }
}

export async function getAcePayInfo(): Promise<AcePayInfo | null> {
  const res = await api.get<AcePayApiResponse<AcePayInfo>>(
    '/api/ace-pay/info',
    {
      skipErrorHandler: true,
    }
  )
  if (!res.data?.success || !res.data.data) {
    return null
  }
  return res.data.data
}

export async function createAcePayCryptoOrder(
  payload: CreateAcePayCryptoOrderRequest
): Promise<AcePayCryptoOrder> {
  const res = await api.post<AcePayApiResponse<AcePayCryptoOrder>>(
    '/api/ace-pay/crypto/orders',
    payload
  )
  const checked = requireServerSuccess(res.data)
  if (!checked.data) {
    throw new Error('Failed to create crypto recharge order')
  }
  return checked.data
}

export async function getAcePayCryptoOrders(
  query: AcePayOrdersQuery = {}
): Promise<AcePayPageInfo<AcePayCryptoOrder>> {
  const page = query.p ?? 1
  const pageSize = query.page_size ?? 10
  const params: Record<string, string | number> = {
    p: page,
    page_size: pageSize,
  }
  if (query.status) {
    params.status = query.status
  }
  const res = await api.get<
    AcePayApiResponse<AcePayPageInfo<AcePayCryptoOrder>>
  >('/api/ace-pay/crypto/orders', { params })
  const checked = requireServerSuccess(res.data)
  return normalizePageInfo(checked.data, page, pageSize)
}

export async function getAcePayCryptoOrderDetail(
  tradeNo: string
): Promise<AcePayCryptoOrder> {
  const res = await api.get<AcePayApiResponse<AcePayCryptoOrder>>(
    `/api/ace-pay/crypto/orders/${encodeURIComponent(tradeNo)}`,
    {
      disableDuplicate: true,
    }
  )
  const checked = requireServerSuccess(res.data)
  if (!checked.data) {
    throw new Error('Order not found')
  }
  return checked.data
}

export async function cancelAcePayCryptoOrder(
  tradeNo: string
): Promise<AcePayCryptoOrder | null> {
  const res = await api.post<AcePayApiResponse<AcePayCryptoOrder | null>>(
    `/api/ace-pay/crypto/orders/${encodeURIComponent(tradeNo)}/cancel`
  )
  const checked = requireServerSuccess(res.data)
  return checked.data ?? null
}

export async function getAcePayAdminConfig(): Promise<AcePayAdminConfig> {
  const res = await api.get<AcePayApiResponse<AcePayAdminConfig>>(
    '/api/ace-pay/admin/config'
  )
  const checked = requireServerSuccess(res.data)
  if (!checked.data) {
    throw new Error('Failed to load AcePay configuration')
  }
  return checked.data
}

export async function updateAcePayAdminConfig(
  payload: AcePayAdminConfig
): Promise<AcePayAdminConfig> {
  const res = await api.put<AcePayApiResponse<AcePayAdminConfig>>(
    '/api/ace-pay/admin/config',
    payload
  )
  const checked = requireServerSuccess(res.data)
  return checked.data ?? payload
}

export async function getAcePayAdminOrders(
  query: AcePayAdminOrdersQuery = {}
): Promise<AcePayPageInfo<AcePayCryptoOrder>> {
  const page = query.p ?? 1
  const pageSize = query.page_size ?? 20
  const params: Record<string, string | number> = {
    p: page,
    page_size: pageSize,
  }
  if (query.keyword?.trim()) {
    params.keyword = query.keyword.trim()
  }
  if (query.status) {
    params.status = query.status
  }
  if (query.chain) {
    params.chain = query.chain
  }
  const res = await api.get<
    AcePayApiResponse<AcePayPageInfo<AcePayCryptoOrder>>
  >('/api/ace-pay/admin/orders', { params })
  const checked = requireServerSuccess(res.data)
  return normalizePageInfo(checked.data, page, pageSize)
}

export async function manualCompleteAcePayAdminOrder(
  tradeNo: string,
  payload: AcePayManualCompleteRequest
): Promise<AcePayCryptoOrder | null> {
  const res = await api.post<AcePayApiResponse<AcePayCryptoOrder | null>>(
    `/api/ace-pay/admin/orders/${encodeURIComponent(tradeNo)}/complete`,
    payload
  )
  const checked = requireServerSuccess(res.data)
  return checked.data ?? null
}

export async function batchCreateAcePayCnyRedemptions(
  payload: AcePayBatchRedemptionRequest
): Promise<AcePayBatchRedemptionResult> {
  const res = await api.post<AcePayApiResponse<AcePayBatchRedemptionResult>>(
    '/api/ace-pay/admin/cny/redemptions',
    payload
  )
  const checked = requireServerSuccess(res.data)
  if (!checked.data) {
    throw new Error('Failed to generate redemption codes')
  }
  return checked.data
}
