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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'

import { AcePayPaymentDialog } from '../components/ace-pay-payment-dialog'
import type { AcePayCryptoOrder } from '../types'

const pendingOrder: AcePayCryptoOrder = {
  trade_no: 'AP202612280099',
  status: 'pending',
  token: 'USDT',
  chain: 'SOL',
  chain_name: 'Solana',
  to_address: '7EcDhSYGxXyscszYEp35KHN8vvw3svAuLKTzXwCFLtV',
  qr_content: '7EcDhSYGxXyscszYEp35KHN8vvw3svAuLKTzXwCFLtV',
  base_amount: '10',
  tail_suffix: '0.0120',
  pay_amount: '10.0120',
  exchange_rate: '1',
  estimated_usd: '10.0120',
  credit_quota: 5006000,
  created_at: 1798406000,
  expires_at: 1798407800,
  server_now: 1798406000,
}

let testI18n: i18n

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: 'en',
    nsSeparator: false,
    resources: { en, zh },
    interpolation: { escapeValue: false },
  })
})

describe('AcePayPaymentDialog', () => {
  it('preserves exact 4-decimal pay_amount string with trailing zero and triggers onPaymentSuccess when poll resolves to success', async () => {
    const user = userEvent.setup()
    const onPaymentSuccess = vi.fn()
    const onOrderChange = vi.fn()

    let currentStatus: AcePayCryptoOrder['status'] = 'pending'
    vi.spyOn(api, 'get').mockImplementation(async () => ({
      data: {
        success: true,
        data: {
          ...pendingOrder,
          status: currentStatus,
        },
      },
    }))

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    render(
      <I18nextProvider i18n={testI18n}>
        <QueryClientProvider client={queryClient}>
          <AcePayPaymentDialog
            open
            onOpenChange={vi.fn()}
            order={pendingOrder}
            onOrderChange={onOrderChange}
            onPaymentSuccess={onPaymentSuccess}
          />
        </QueryClientProvider>
      </I18nextProvider>
    )

    // Must display exact string "10.0120" without Number truncation to "10.012"
    const amountEl = await screen.findByTestId('ace-pay-exact-amount')
    expect(amountEl).toHaveTextContent('10.0120')
    expect(screen.getByTestId('ace-pay-to-address')).toHaveTextContent(
      pendingOrder.to_address
    )
    expect(
      await screen.findByLabelText('Remaining valid time')
    ).toHaveTextContent(/\d{2}:\d{2}/)

    // Simulate on-chain confirmation detected on next status check
    currentStatus = 'success'
    await user.click(screen.getByRole('button', { name: 'Refresh Status' }))

    await waitFor(() => {
      expect(onPaymentSuccess).toHaveBeenCalledWith(
        expect.objectContaining({
          trade_no: 'AP202612280099',
          status: 'success',
        })
      )
    })
    expect(screen.getByText('Payment Confirmed')).toBeVisible()
  })

  it('cancels pending order after confirmation dialog approval', async () => {
    const user = userEvent.setup()
    const onOrderCancelled = vi.fn()
    const onOpenChange = vi.fn()

    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: pendingOrder },
    })
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        data: { ...pendingOrder, status: 'cancelled' },
      },
    })

    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
        mutations: { retry: false },
      },
    })

    render(
      <I18nextProvider i18n={testI18n}>
        <QueryClientProvider client={queryClient}>
          <AcePayPaymentDialog
            open
            onOpenChange={onOpenChange}
            order={pendingOrder}
            onOrderCancelled={onOrderCancelled}
          />
        </QueryClientProvider>
      </I18nextProvider>
    )

    await user.click(
      await screen.findByRole('button', { name: 'Cancel & Re-order' })
    )
    await user.click(
      await screen.findByRole('button', { name: 'Confirm Cancel' })
    )

    await waitFor(() => {
      expect(postSpy).toHaveBeenCalledWith(
        '/api/ace-pay/crypto/orders/AP202612280099/cancel'
      )
    })
    expect(onOrderCancelled).toHaveBeenCalledWith('AP202612280099')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})
