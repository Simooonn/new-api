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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import { api } from '@/lib/api'

import { AcePayOrdersDialog } from '../components/ace-pay-orders-dialog'
import { DEFAULT_ACE_PAY_ADMIN_CONFIG } from '../constants'
import {
  createAcePayAdminSchema,
  toAcePayAdminFormValues,
} from '../lib/admin-schema'
import type { AcePayCryptoOrder } from '../types'

const samplePendingOrder: AcePayCryptoOrder = {
  trade_no: 'AP202612280555',
  status: 'pending',
  token: 'USDC',
  chain: 'BSC',
  chain_name: 'BNB Smart Chain',
  to_address: '0x2222222222222222222222222222222222222222',
  base_amount: '100',
  tail_suffix: '0.0088',
  pay_amount: '100.0088',
  exchange_rate: '1',
  estimated_usd: '100.0088',
  credit_quota: 50004400,
  created_at: 1798406000,
  expires_at: 1798407800,
}

let testI18n: i18n

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: 'en',
    nsSeparator: false,
    resources: { en },
    interpolation: { escapeValue: false },
  })
})

describe('AcePayOrdersDialog and schema validation', () => {
  it('lists user crypto orders and opens payment details for a pending order', async () => {
    const user = userEvent.setup()
    const onSelectOrder = vi.fn()
    const onOpenChange = vi.fn()

    vi.spyOn(api, 'get').mockResolvedValue({
      data: {
        success: true,
        data: {
          page: 1,
          page_size: 10,
          total: 1,
          items: [samplePendingOrder],
        },
      },
    })

    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })

    render(
      <I18nextProvider i18n={testI18n}>
        <QueryClientProvider client={queryClient}>
          <AcePayOrdersDialog
            open
            onOpenChange={onOpenChange}
            onSelectOrder={onSelectOrder}
          />
        </QueryClientProvider>
      </I18nextProvider>
    )

    expect(await screen.findByText('AP202612280555')).toBeVisible()
    expect(screen.getByText('100.0088 USDC')).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'View Payment Info' }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
    expect(onSelectOrder).toHaveBeenCalledWith(samplePendingOrder)
  })

  it('validates EVM and Solana addresses and duplicate CNY tiers in admin schema', () => {
    const schema = createAcePayAdminSchema(testI18n.t)
    const baseValues = toAcePayAdminFormValues(DEFAULT_ACE_PAY_ADMIN_CONFIG)

    const invalidResult = schema.safeParse({
      ...baseValues,
      cny_tiers: [
        { cny_amount: 50, shop_url: '' },
        { cny_amount: 50, shop_url: '' },
      ],
      eth_enabled: true,
      eth_address: 'not-an-evm-address',
      sol_enabled: true,
      sol_address: '0xinvalidsolana',
    })

    expect(invalidResult.success).toBe(false)
    if (!invalidResult.success) {
      const messages = invalidResult.error.issues.map((issue) => issue.message)
      expect(messages).toContain('Duplicate CNY tier amount')
      expect(messages).toContain(
        'Invalid EVM address format (expected 0x followed by 40 hex characters)'
      )
      expect(messages).toContain('Invalid Solana Base58 wallet address')
    }
  })
})
