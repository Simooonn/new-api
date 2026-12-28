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
import { toast } from 'sonner'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import en from '@/i18n/locales/en.json'
import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'

import { AcePayTierCardDialog } from '../components/ace-pay-tier-card-dialog'

type CapturedDownload = { filename: string; blob: Blob }

function captureTxtDownloads() {
  const downloads: CapturedDownload[] = []
  let latestBlob: Blob
  vi.stubGlobal(
    'URL',
    Object.assign(class extends URL {}, {
      createObjectURL: vi.fn((blob: Blob) => {
        latestBlob = blob
        return 'blob:acepay-cards'
      }),
      revokeObjectURL: vi.fn(),
    })
  )
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement
  ) {
    downloads.push({ filename: this.download, blob: latestBlob })
  })
  return downloads
}

function readBlobText(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.addEventListener('load', () => resolve(String(reader.result)), {
      once: true,
    })
    reader.addEventListener('error', () => reject(reader.error), { once: true })
    reader.readAsText(blob)
  })
}

let testI18n: i18n

function renderTierDialog(props: {
  cnyAmount: number
  exchangeRate?: string
  complianceConfirmed?: boolean
}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })
  return render(
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={queryClient}>
        <AcePayTierCardDialog
          open
          onOpenChange={vi.fn()}
          cnyAmount={props.cnyAmount}
          exchangeRate={props.exchangeRate ?? '6.7'}
          complianceConfirmed={props.complianceConfirmed ?? true}
        />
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

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('AcePayTierCardDialog', () => {
  it('validates 1–5000 count bounds, generates 1000 cards via API, auto-copies to clipboard, previews safely, and exports full .txt file', async () => {
    const downloads = captureTxtDownloads()
    const user = userEvent.setup()
    const writeTextSpy = vi
      .spyOn(navigator.clipboard, 'writeText')
      .mockResolvedValue(undefined)
    const toastSuccessSpy = vi.spyOn(toast, 'success')
    const toastErrorSpy = vi.spyOn(toast, 'error')

    const generatedKeys = Array.from(
      { length: 1000 },
      (_, idx) => `cdk_2000_${String(idx + 1).padStart(4, '0')}`
    )
    const postSpy = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        data: {
          name: 'VIP-CNY2000',
          cny_amount: 2000,
          exchange_rate: '6.7',
          estimated_usd: '298.51',
          quota: 149253731,
          count: 1000,
          keys: generatedKeys,
        },
      },
    })

    renderTierDialog({ cnyAmount: 2000, exchangeRate: '6.7' })

    expect(screen.getByTestId('ace-pay-tier-dialog-cny')).toHaveTextContent(
      '¥2,000'
    )
    expect(screen.getByTestId('ace-pay-tier-dialog-rate')).toHaveTextContent(
      '¥6.7 = $1'
    )
    expect(screen.getByTestId('ace-pay-tier-dialog-usd')).toHaveTextContent(
      '$298.51'
    )

    const countInput = screen.getByLabelText('生成张数（1 ~ 5,000 张）')
    const generateBtn = screen.getByRole('button', { name: '立即生成卡密' })

    // Out-of-range > 5000 shows error and disables submit
    await user.clear(countInput)
    await user.type(countInput, '5001')
    expect(
      screen.getByText('单次批量制卡数量需在 1 到 5,000 张之间')
    ).toBeVisible()
    expect(generateBtn).toBeDisabled()

    // Select 1,000 preset + optional batch name
    await user.click(screen.getByRole('button', { name: '1,000' }))
    await user.type(screen.getByLabelText('批次名称（选填）'), 'VIP-CNY2000')
    expect(generateBtn).toBeEnabled()

    await user.click(generateBtn)

    await waitFor(() => {
      expect(postSpy).toHaveBeenCalledWith(
        '/api/ace-pay/admin/cny/redemptions',
        {
          cny_amount: 2000,
          count: 1000,
          exchange_rate: '6.7',
          name: 'VIP-CNY2000',
        }
      )
    })

    const preview = await screen.findByTestId('ace-pay-generated-keys-preview')
    const previewLines = (preview as HTMLTextAreaElement).value.split('\n')
    expect(previewLines).toHaveLength(50)
    expect(previewLines[0]).toBe('cdk_2000_0001')
    expect(previewLines[49]).toBe('cdk_2000_0050')

    await waitFor(() => {
      expect(writeTextSpy).toHaveBeenCalledWith(generatedKeys.join('\n'))
      expect(toastSuccessSpy).toHaveBeenCalledWith(
        '已生成 1000 张兑换卡密并自动复制到剪贴板'
      )
    })
    expect(toastErrorSpy).not.toHaveBeenCalled()

    await user.click(screen.getByRole('button', { name: '下载 .txt 卡密文件' }))
    expect(downloads).toHaveLength(1)
    expect(downloads[0].filename).toBe('acepay-cny2000-1000pcs.txt')
    const downloadedContent = await readBlobText(downloads[0].blob)
    expect(downloadedContent).toBe(`${generatedKeys.join('\n')}\n`)
  })

  it('gracefully falls back without error when browser blocks automatic clipboard write after card generation', async () => {
    const user = userEvent.setup()
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(
      new Error('NotAllowedError')
    )
    const originalExecCommand = document.execCommand
    Object.defineProperty(document, 'execCommand', {
      configurable: true,
      value: vi.fn(() => false),
    })
    const toastSuccessSpy = vi.spyOn(toast, 'success')
    const toastErrorSpy = vi.spyOn(toast, 'error')

    vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        data: {
          name: 'AcePay-CNY50',
          cny_amount: 50,
          exchange_rate: '6.7',
          estimated_usd: '7.46',
          quota: 3731343,
          count: 2,
          keys: ['cdk_50_0001', 'cdk_50_0002'],
        },
      },
    })

    try {
      renderTierDialog({ cnyAmount: 50, exchangeRate: '6.7' })
      await user.click(screen.getByRole('button', { name: '立即生成卡密' }))

      expect(
        await screen.findByTestId('ace-pay-generated-keys-preview')
      ).toHaveValue('cdk_50_0001\ncdk_50_0002')
      await waitFor(() => {
        expect(toastSuccessSpy).toHaveBeenCalledWith(
          '已成功批量生成 2 张兑换卡密'
        )
      })
      expect(toastErrorSpy).not.toHaveBeenCalled()
      expect(
        screen.getByRole('button', { name: '一键复制全部卡密' })
      ).toBeVisible()
      expect(
        screen.getByRole('button', { name: '下载 .txt 卡密文件' })
      ).toBeVisible()
    } finally {
      Object.defineProperty(document, 'execCommand', {
        configurable: true,
        value: originalExecCommand,
      })
    }
  })

  it('generates standard (<1000) and enterprise (>=1000) compliant Liandong Shop listing copy dynamically', async () => {
    const user = userEvent.setup()

    const { unmount } = renderTierDialog({
      cnyAmount: 100,
      exchangeRate: '6.7',
    })

    await user.click(screen.getByRole('tab', { name: '链动小铺合规上架文案' }))

    expect(screen.getByTestId('ace-pay-listing-title')).toHaveValue(
      'API 接口调用额度凭证 · ¥100 面值（折合 $14.93 站内额度） | 自动发货'
    )
    const standardDesc = (
      screen.getByTestId('ace-pay-listing-description') as HTMLTextAreaElement
    ).value
    expect(standardDesc).toContain('【一、交付规格】')
    expect(standardDesc).toContain('【二、适用须知】')
    expect(standardDesc).toContain('【三、服务范围与合规声明】')
    expect(standardDesc).toContain('【四、核销与售后保障】')
    expect(standardDesc).toContain('LD 开头平台订单号')

    unmount()

    renderTierDialog({
      cnyAmount: 2000,
      exchangeRate: '6.7',
    })
    await user.click(screen.getByRole('tab', { name: '链动小铺合规上架文案' }))

    expect(screen.getByTestId('ace-pay-listing-title')).toHaveValue(
      '企业与大客户专享 · ¥2000 API 技术服务额度凭证（折合 $298.51 站内额度）'
    )
    const enterpriseDesc = (
      screen.getByTestId('ace-pay-listing-description') as HTMLTextAreaElement
    ).value
    expect(enterpriseDesc).toContain('高频调用团队与企业大客户')
  })
})
