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
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { useState } from 'react'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { SettingsPageProvider } from '@/features/system-settings/components/settings-page-context'
import en from '@/i18n/locales/en.json'
import { api } from '@/lib/api'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { AcePaySettingsSection } from '../components/ace-pay-settings-section'
import { DEFAULT_ACE_PAY_ADMIN_CONFIG } from '../constants'
import type { AcePayAdminConfig, AcePayCryptoOrder } from '../types'

const initialAdminConfig: AcePayAdminConfig = {
  ...DEFAULT_ACE_PAY_ADMIN_CONFIG,
  enabled: true,
  keep_legacy_topup: true,
  cny_enabled: true,
  cny_exchange_rate: '6.7',
  cny_shop_url: 'https://shop.example.com',
  cny_tiers: [{ cny_amount: 100, shop_url: '' }],
  crypto_enabled: true,
  crypto_usd_rate: '1',
  eth_enabled: true,
  eth_address: '0x1111111111111111111111111111111111111111',
  eth_rpc_configured: true,
  eth_confirmations: 6,
}

const adminPendingOrder: AcePayCryptoOrder = {
  trade_no: 'AP202612280777',
  user_id: 42,
  status: 'pending',
  token: 'USDC',
  chain: 'ETH',
  chain_name: 'Ethereum',
  to_address: '0x1111111111111111111111111111111111111111',
  base_amount: '50',
  tail_suffix: '0.0042',
  pay_amount: '50.0042',
  exchange_rate: '1',
  estimated_usd: '50.0042',
  credit_quota: 25002100,
  created_at: 1798406000,
  expires_at: 1798407800,
}

let testI18n: i18n

function createSettingsFixture(complianceConfirmed: boolean) {
  return function SettingsFixture() {
    const [container, setContainer] = useState<HTMLDivElement | null>(null)
    const [client] = useState(
      () =>
        new QueryClient({
          defaultOptions: {
            queries: { retry: false },
            mutations: { retry: false },
          },
        })
    )
    return (
      <I18nextProvider i18n={testI18n}>
        <QueryClientProvider client={client}>
          <div ref={setContainer} />
          <SettingsPageProvider actionsContainer={container}>
            <AcePaySettingsSection complianceConfirmed={complianceConfirmed} />
          </SettingsPageProvider>
        </QueryClientProvider>
      </I18nextProvider>
    )
  }
}

async function renderSettings(complianceConfirmed = true) {
  const route = createRootRoute({
    component: createSettingsFixture(complianceConfirmed),
  })
  const router = createRouter({
    routeTree: route,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  return render(<RouterProvider router={router} />)
}

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.use(initReactI18next).init({
    lng: 'en',
    fallbackLng: 'en',
    nsSeparator: false,
    resources: { en },
    interpolation: { escapeValue: false },
  })
  useAuthStore.getState().auth.setUser({
    id: 1,
    username: 'root',
    role: ROLE.SUPER_ADMIN,
  })
})

afterEach(() => {
  useAuthStore.getState().auth.reset()
})

describe('AcePaySettingsSection', () => {
  it('warns when payment compliance is unconfirmed and hides manual order completion button', async () => {
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/ace-pay/admin/config') {
        return { data: { success: true, data: initialAdminConfig } }
      }
      return {
        data: {
          success: true,
          data: {
            page: 1,
            page_size: 20,
            total: 1,
            items: [adminPendingOrder],
          },
        },
      }
    })

    await renderSettings(false)

    expect(
      await screen.findByText('Payment Compliance Confirmation Required')
    ).toBeVisible()
    expect(await screen.findByText('AP202612280777')).toBeVisible()
    expect(screen.queryByRole('button', { name: 'Manual Complete' })).toBeNull()
  })

  it('submits updated tiers and clear_eth_rpc flag, and performs manual order completion', async () => {
    const user = userEvent.setup()
    vi.spyOn(api, 'get').mockImplementation(async (url) => {
      if (url === '/api/ace-pay/admin/config') {
        return { data: { success: true, data: initialAdminConfig } }
      }
      return {
        data: {
          success: true,
          data: {
            page: 1,
            page_size: 20,
            total: 1,
            items: [adminPendingOrder],
          },
        },
      }
    })

    const putSpy = vi
      .spyOn(api, 'put')
      .mockImplementation(async (_url, body) => ({
        data: { success: true, data: body },
      }))
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        data: { ...adminPendingOrder, status: 'manual' },
      },
    })

    await renderSettings(true)

    expect(await screen.findByText('General Channel Controls')).toBeVisible()

    // Open tier batch card / listing copy dialog from CNY tier row
    await user.click(
      screen.getByRole('button', {
        name: 'Batch Cards / Listing Copy for ¥100',
      })
    )
    expect(
      await screen.findByText('Batch Cards & Shop Listing Copy · ¥100')
    ).toBeVisible()
    await user.keyboard('{Escape}')

    // Add a CNY tier and mark custom ETH RPC for explicit clearing
    await user.click(screen.getByRole('button', { name: 'Add Tier' }))
    await user.click(screen.getByRole('button', { name: 'Clear Custom RPC' }))
    expect(screen.getByText('Will clear custom RPC on save')).toBeVisible()

    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => {
      expect(putSpy).toHaveBeenCalledWith(
        '/api/ace-pay/admin/config',
        expect.objectContaining({
          clear_eth_rpc: true,
          eth_rpc_url: '',
          cny_tiers: [
            { cny_amount: 100, shop_url: '' },
            { cny_amount: 150, shop_url: '' },
          ],
        })
      )
    })

    // Manual complete an order from admin orders card
    await user.click(
      await screen.findByRole('button', { name: 'Manual Complete' })
    )
    await user.type(
      screen.getByLabelText('On-chain Tx Hash / Signature (Optional)'),
      '0xabc123'
    )
    await user.type(
      screen.getByLabelText('Audit Note (Optional)'),
      'Rounded transfer verified on Etherscan'
    )
    await user.click(
      screen.getByRole('button', { name: 'Confirm & Credit Quota' })
    )

    await waitFor(() => {
      expect(postSpy).toHaveBeenCalledWith(
        '/api/ace-pay/admin/orders/AP202612280777/complete',
        {
          tx_hash: '0xabc123',
          note: 'Rounded transfer verified on Etherscan',
        }
      )
    })
  })
})
