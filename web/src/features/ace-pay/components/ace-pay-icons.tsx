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
import { cn } from '@/lib/utils'

import type { AcePayChainCode, AcePayTokenSymbol } from '../types'

interface TokenIconProps {
  token: AcePayTokenSymbol
  className?: string
}

export function AcePayTokenIcon(props: TokenIconProps) {
  if (props.token === 'USDC') {
    return (
      <svg
        viewBox='0 0 32 32'
        className={cn('size-7 shrink-0', props.className)}
        aria-hidden='true'
      >
        <circle cx='16' cy='16' r='16' fill='#2775CA' />
        <path
          fill='#FFFFFF'
          d='M20.02 18.12c0-2.12-1.28-2.85-3.84-3.16-1.82-.24-2.18-.72-2.18-1.56 0-.84.62-1.38 1.86-1.38 1.12 0 1.74.38 2.04 1.28.06.18.24.3.42.3h.98c.26 0 .46-.22.4-.48-.28-1.34-1.24-2.34-2.76-2.6v-1.5c0-.24-.2-.44-.44-.44h-.9c-.24 0-.44.2-.44.44v1.46c-1.82.26-2.98 1.42-2.98 2.94 0 2.02 1.24 2.8 3.8 3.12 1.72.26 2.22.68 2.22 1.64 0 .96-.82 1.62-2.06 1.62-1.58 0-2.14-.66-2.34-1.56-.06-.22-.24-.34-.44-.34h-1.02c-.26 0-.46.22-.4.48.32 1.6 1.38 2.54 3.12 2.82v1.52c0 .24.2.44.44.44h.9c.24 0 .44-.2.44-.44v-1.5c1.92-.3 3.18-1.54 3.18-3.1z'
        />
        <path
          fill='#FFFFFF'
          d='M12.64 24.48c-4.66-1.68-7.08-6.86-5.4-11.52 1-2.78 3.2-4.88 5.98-5.74.22-.08.38-.28.38-.52v-.86c0-.32-.3-.56-.6-.46-5.74 1.82-8.92 7.94-7.1 13.68 1.1 3.48 3.86 6.2 7.36 7.26.3.1.6-.14.6-.46v-.86c0-.24-.14-.44-.38-.52h-.84zm6.76-18.64c-.3-.1-.6.14-.6.46v.86c0 .24.16.44.38.52 4.66 1.68 7.08 6.86 5.4 11.52-1 2.78-3.2 4.88-5.98 5.74-.22.08-.38.28-.38.52v.86c0 .32.3.56.6.46 5.74-1.82 8.92-7.94 7.1-13.68-1.1-3.48-3.86-6.2-7.36-7.26h.84z'
        />
      </svg>
    )
  }

  return (
    <svg
      viewBox='0 0 32 32'
      className={cn('size-7 shrink-0', props.className)}
      aria-hidden='true'
    >
      <circle cx='16' cy='16' r='16' fill='#26A17B' />
      <path
        fill='#FFFFFF'
        d='M17.92 17.38v-.01c-.11.01-.68.04-1.94.04-1.01 0-1.72-.03-1.97-.04v.01c-3.88-.17-6.78-.85-6.78-1.66 0-.81 2.9-1.49 6.78-1.66v2.65c.26.02.98.06 1.99.06 1.21 0 1.81-.05 1.92-.06v-2.65c3.87.17 6.76.85 6.76 1.66 0 .81-2.89 1.49-6.76 1.66zm0-3.59v-2.37h5.41V7.81H8.69v3.61h5.41v2.37c-4.4.2-7.71 1.07-7.71 2.11s3.31 1.91 7.71 2.11v7.56h3.82V18c4.39-.2 7.69-1.07 7.69-2.11s-3.3-1.91-7.69-2.1z'
      />
    </svg>
  )
}

interface ChainIconProps {
  chain: AcePayChainCode
  className?: string
}

export function AcePayChainIcon(props: ChainIconProps) {
  if (props.chain === 'ETH') {
    return (
      <svg
        viewBox='0 0 32 32'
        className={cn('size-7 shrink-0', props.className)}
        aria-hidden='true'
      >
        <circle cx='16' cy='16' r='16' fill='#627EEA' />
        <path
          fill='#FFFFFF'
          fillOpacity='0.6'
          d='M16.5 4v8.87l7.5 3.35L16.5 4z'
        />
        <path fill='#FFFFFF' d='M16.5 4L9 16.22l7.5-3.35V4z' />
        <path
          fill='#FFFFFF'
          fillOpacity='0.6'
          d='M16.5 21.97v6.03L24 17.62l-7.5 4.35z'
        />
        <path fill='#FFFFFF' d='M16.5 28v-6.03L9 17.62 16.5 28z' />
        <path
          fill='#FFFFFF'
          fillOpacity='0.2'
          d='M16.5 20.57l7.5-4.35-7.5-3.35v7.7z'
        />
        <path
          fill='#FFFFFF'
          fillOpacity='0.6'
          d='M9 16.22l7.5 4.35v-7.7L9 16.22z'
        />
      </svg>
    )
  }

  if (props.chain === 'BSC') {
    return (
      <svg
        viewBox='0 0 32 32'
        className={cn('size-7 shrink-0', props.className)}
        aria-hidden='true'
      >
        <circle cx='16' cy='16' r='16' fill='#F0B90B' />
        <path
          fill='#FFFFFF'
          d='M12.12 13.5l3.88-3.88 3.88 3.88 2.26-2.26L16 5.1l-6.14 6.14 2.26 2.26zM6.5 16l2.26-2.26L11.02 16l-2.26 2.26L6.5 16zm5.62 2.5L16 22.38l3.88-3.88 2.26 2.26L16 26.9l-6.14-6.14 2.26-2.26zM20.98 16l2.26-2.26L25.5 16l-2.26 2.26L20.98 16zm-2.69 0L16 13.71 13.71 16 16 18.29 18.29 16z'
        />
      </svg>
    )
  }

  return (
    <svg
      viewBox='0 0 32 32'
      className={cn('size-7 shrink-0', props.className)}
      aria-hidden='true'
    >
      <circle cx='16' cy='16' r='16' fill='#14171A' />
      <defs>
        <linearGradient
          id='ace-pay-sol-grad'
          x1='7'
          y1='23'
          x2='25'
          y2='9'
          gradientUnits='userSpaceOnUse'
        >
          <stop stopColor='#9945FF' />
          <stop offset='0.5' stopColor='#14F195' />
          <stop offset='1' stopColor='#00C2FF' />
        </linearGradient>
      </defs>
      <path
        fill='url(#ace-pay-sol-grad)'
        d='M9.9 20.62c.13-.13.31-.2.5-.2h13.52c.32 0 .48.38.25.61l-2.42 2.42c-.13.13-.31.2-.5.2H7.73c-.32 0-.48-.38-.25-.61l2.42-2.42zm0-12.07c.14-.13.31-.2.5-.2h13.52c.32 0 .48.38.25.61l-2.42 2.42c-.13.13-.31.2-.5.2H7.73c-.32 0-.48-.38-.25-.61l2.42-2.42zm11.85 5.95c-.13-.13-.31-.2-.5-.2H7.73c-.32 0-.48.38-.25.61l2.42 2.42c.13.13.31.2.5.2h13.52c.32 0 .48-.38.25-.61l-2.42-2.42z'
      />
    </svg>
  )
}
