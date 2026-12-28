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
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance, type i18n } from 'i18next'
import { I18nextProvider, initReactI18next } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'

import { AcePayRechargeCard } from '../components/ace-pay-recharge-card'
import type { AcePayCryptoOrder, AcePayInfo } from '../types'

const sampleInfo: AcePayInfo = {
  enabled: true,
  keep_legacy_topup: false,
  compliance_confirmed: true,
  quota_per_unit: 500000,
  cny: {
    enabled: true,
    exchange_rate: '6.7',
    shop_url: 'https://shop.example.com/global',
    enable_redemption: true,
    tiers: [
      {
        cny_amount: 10,
        estimated_usd: '1.49',
        estimated_quota: 746268,
        target_url: 'https://shop.example.com/tier-10',
      },
      {
        cny_amount: 100,
        estimated_usd: '14.93',
        estimated_quota: 7462686,
        target_url: '',
      },
    ],
  },
  crypto: {
    enabled: true,
    usd_rate: '1',
    credit_tail: true,
    min_amount: 1,
    max_amount: 10000,
    presets: [5, 10, 20, 50, 100, 500],
    order_expire_seconds: 1800,
    tokens: ['USDC', 'USDT'],
    chains: [
      {
        chain: 'ETH',
        name: 'Ethereum',
        tokens: ['USDC', 'USDT'],
        confirmations: 6,
        enabled: true,
      },
      {
        chain: 'SOL',
        name: 'Solana',
        tokens: ['USDC', 'USDT'],
        confirmations: 1,
        enabled: true,
      },
    ],
  },
}

const createdOrderFixture: AcePayCryptoOrder = {
  trade_no: 'AP202612280001',
  status: 'pending',
  token: 'USDC',
  chain: 'ETH',
  chain_name: 'Ethereum',
  to_address: '0x1111111111111111111111111111111111111111',
  qr_content: '0x1111111111111111111111111111111111111111',
  base_amount: '20',
  tail_suffix: '0.0120',
  pay_amount: '20.0120',
  exchange_rate: '1',
  estimated_usd: '20.0120',
  credit_quota: 10006000,
  created_at: 1798406000,
  expires_at: 1798407800,
  server_now: 1798406000,
}

let testI18n: i18n

function renderCard(
  info: AcePayInfo = sampleInfo,
  onRechargeSuccess = vi.fn()
) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })
  return render(
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={queryClient}>
        <AcePayRechargeCard info={info} onRechargeSuccess={onRechargeSuccess} />
      </QueryClientProvider>
    </I18nextProvider>
  )
}

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.use(initReactI18next).init({
    lng: 'zh',
    fallbackLng: 'en',
    nsSeparator: false,
    resources: { en, zh },
    interpolation: { escapeValue: false },
  })
})

describe('AcePayRechargeCard', () => {
  it('renders CNY tiers, updates payable summary and external shop link, and redeems code', async () => {
    const user = userEvent.setup()
    const onRechargeSuccess = vi.fn()
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: { id: 1, quota: 500000 } },
    })
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({
      data: { success: true, data: 500000 },
    })

    renderCard(sampleInfo, onRechargeSuccess)

    const cnyRateBadge = screen.getByTestId('ace-pay-cny-rate-badge')
    expect(cnyRateBadge).toBeVisible()
    expect(cnyRateBadge).toHaveTextContent('¥6.7 = $1 站内额度')

    const payableSummary = screen.getByTestId('ace-pay-cny-payable-summary')
    expect(payableSummary).toBeVisible()
    expect(payableSummary).toHaveTextContent(
      '应付 ¥10 · 预计到账 $1.49 站内额度'
    )
    expect(screen.getByTestId('ace-pay-cny-payable-amount')).toHaveTextContent(
      '¥10'
    )
    expect(screen.getByTestId('ace-pay-cny-estimated-usd')).toHaveTextContent(
      '$1.49'
    )

    const shopLink = screen.getByRole('link', { name: /卡网购买/ })
    expect(shopLink).toHaveAttribute('href', 'https://shop.example.com/tier-10')
    expect(shopLink).toHaveAttribute('rel', 'noopener noreferrer')
    expect(shopLink).toHaveAttribute('target', '_blank')

    await user.click(screen.getByRole('button', { name: /¥\s*100/ }))
    expect(payableSummary).toHaveTextContent(
      '应付 ¥100 · 预计到账 $14.93 站内额度'
    )
    expect(screen.getByTestId('ace-pay-cny-payable-amount')).toHaveTextContent(
      '¥100'
    )
    expect(screen.getByTestId('ace-pay-cny-estimated-usd')).toHaveTextContent(
      '$14.93'
    )
    expect(screen.getByRole('link', { name: /卡网购买/ })).toHaveAttribute(
      'href',
      'https://shop.example.com/global'
    )

    await act(() => testI18n.changeLanguage('en'))
    expect(cnyRateBadge).toHaveTextContent('¥6.7 = $1 site credit')
    expect(payableSummary).toHaveTextContent(
      'Payable ¥100 · Est. $14.93 site credit'
    )
    await act(() => testI18n.changeLanguage('zh'))

    const codeInput = screen.getByPlaceholderText('输入您的兑换码')
    await user.type(codeInput, 'ACE-CODE-2026')
    await user.click(screen.getByRole('button', { name: '兑换 ->' }))

    await waitFor(() => {
      expect(postSpy).toHaveBeenCalledWith('/api/user/topup', {
        key: 'ACE-CODE-2026',
      })
      expect(onRechargeSuccess).toHaveBeenCalledTimes(1)
    })
  })

  it('disables card shop purchase with friendly message when no URL is configured', () => {
    renderCard({
      ...sampleInfo,
      cny: {
        ...sampleInfo.cny,
        shop_url: '',
        tiers: [
          {
            cny_amount: 50,
            estimated_usd: '7.46',
            estimated_quota: 3731343,
            target_url: '',
          },
        ],
      },
    })

    expect(
      screen.getByText('管理员暂未配置购卡链接，请联系管理员。')
    ).toBeVisible()
    expect(screen.queryByRole('link', { name: /卡网购买/ })).toBeNull()
  })

  it('creates a crypto order with string amount, keeps strictly 3 networks, and preserves pending order across tab switches', async () => {
    const user = userEvent.setup()
    vi.spyOn(api, 'get').mockResolvedValue({
      data: { success: true, data: createdOrderFixture },
    })
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({
      data: { success: true, data: createdOrderFixture },
    })

    renderCard(sampleInfo)

    await user.click(screen.getByRole('tab', { name: 'USDT / USDC 充值' }))

    const cryptoRateBadge = screen.getByTestId('ace-pay-crypto-rate-badge')
    expect(cryptoRateBadge).toBeVisible()
    expect(cryptoRateBadge).toHaveTextContent('1 USDC = $1')
    await user.click(screen.getByRole('button', { name: 'USDT' }))
    expect(cryptoRateBadge).toHaveTextContent('1 USDT = $1')
    await user.click(screen.getByRole('button', { name: 'USDC' }))
    const ethBtn = screen.getByRole('button', { name: /Ethereum/ })
    const bscBtn = screen.getByRole('button', { name: /BNB Smart Chain/ })
    const solBtn = screen.getByRole('button', { name: /Solana/ })
    expect(ethBtn).toBeEnabled()
    expect(bscBtn).toBeDisabled()
    expect(solBtn).toBeEnabled()

    // Quick preset updates estimated balance
    await user.click(screen.getByRole('button', { name: '20' }))
    expect(screen.getByTestId('ace-pay-estimated-balance')).toHaveTextContent(
      '$20.0000'
    )

    // Submit creates order with string amount and opens payment dialog
    await user.click(screen.getByRole('button', { name: /查看付款信息/ }))
    await waitFor(() => {
      expect(postSpy).toHaveBeenCalledWith('/api/ace-pay/crypto/orders', {
        token: 'USDC',
        chain: 'ETH',
        amount: '20',
      })
    })

    expect(await screen.findByTestId('ace-pay-exact-amount')).toHaveTextContent(
      '20.0120'
    )

    // Close payment dialog, switch to CNY via "已有兑换码", verify focus, then switch back to Crypto
    await user.click(screen.getByRole('button', { name: '关闭' }))
    expect(screen.getByRole('button', { name: /查看付款信息/ })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: /已有兑换码/ }))

    const codeInput = await screen.findByPlaceholderText('输入您的兑换码')
    await waitFor(() => {
      expect(codeInput).toHaveFocus()
    })

    await user.click(screen.getByRole('tab', { name: 'USDT / USDC 充值' }))
    expect(
      screen.getByText(/待支付订单 AP202612280001：待转入 20\.0120 USDC/)
    ).toBeVisible()
    expect(screen.getByRole('button', { name: '继续支付' })).toBeVisible()
  })
})
