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
import { fireEvent, render, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, test } from 'vitest'

let shouldReduceMotion = false
const reducedMotionMediaQuery = window.matchMedia('(prefers-reduced-motion)')
Object.defineProperty(reducedMotionMediaQuery, 'matches', {
  configurable: true,
  get: () => shouldReduceMotion,
})
Object.defineProperty(window, 'matchMedia', {
  configurable: true,
  value: () => reducedMotionMediaQuery,
})

function setReducedMotion(value: boolean) {
  shouldReduceMotion = value
  reducedMotionMediaQuery.dispatchEvent(new Event('change'))
}

const { useState } = await import('react')
const { createInstance } = await import('i18next')
const { I18nextProvider, initReactI18next } = await import('react-i18next')
const { ApiKeyGroupCombobox } = await import('../api-key-group-combobox')
const { DEFAULT_CURRENCY_CONFIG, useSystemConfigStore } =
  await import('@/stores/system-config-store')

const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: {
    en: {
      translation: {
        Auto: 'Auto',
        Ratio: 'Ratio',
        'Search...': 'Search...',
        'No group found.': 'No group found.',
        'Select a group': 'Select a group',
      },
    },
  },
})

const options = [
  {
    value: 'auto',
    label: 'auto',
    desc: 'Global automatic routing',
    ratio: '自动',
  },
  { value: 'default', label: 'default', desc: 'User group', ratio: 1 },
  { value: 'vip', label: 'vip', desc: 'Priority group', ratio: 3 },
]

function Harness(props: { initialValue: string }) {
  const [value, setValue] = useState(props.initialValue)

  return (
    <I18nextProvider i18n={i18n}>
      <ApiKeyGroupCombobox
        options={options}
        value={value}
        onValueChange={setValue}
      />
      <output data-testid='selected-group'>{value}</output>
    </I18nextProvider>
  )
}

function getTrigger(): HTMLButtonElement {
  return screen.getByRole('combobox')
}

function getCommandItem(label: string): HTMLElement {
  const item = [
    ...document.querySelectorAll<HTMLElement>('[data-slot="command-item"]'),
  ].find((candidate) => candidate.textContent?.includes(label))
  if (!item) {
    throw new Error(`Expected command item containing "${label}"`)
  }
  return item
}

describe('API key group combobox Auto effect', () => {
  test('labels partial reference coverage and keeps savings visible after selection', () => {
    render(
      <I18nextProvider i18n={i18n}>
        <ApiKeyGroupCombobox
          options={[
            {
              value: 'pool',
              label: 'Pool',
              ratio: 0.3,
              comparison: {
                factor: 0.25,
                uniform: true,
                priceCount: 3,
                comparableModels: 1,
                totalModels: 2,
              },
            },
          ]}
          value='pool'
          onValueChange={() => undefined}
        />
      </I18nextProvider>
    )
    expect(getTrigger()).toHaveTextContent(
      'Comparable models: about 75% below reference'
    )
    expect(getTrigger()).not.toHaveTextContent('0.3x')
    fireEvent.click(getTrigger())
    expect(getCommandItem('Pool')).toHaveTextContent(
      'Comparable models: about 75% below reference'
    )
    const priceBadge = within(getCommandItem('Pool'))
      .getByText('Comparable models: about 75% below reference')
      .closest('[data-slot="badge"]')
    expect(priceBadge?.parentElement).toHaveClass('basis-full', 'sm:basis-auto')
  })
  test('a discounted option hides the built-in trailing tick so no blank row follows the badge, keeping its own check', () => {
    render(
      <I18nextProvider i18n={i18n}>
        <ApiKeyGroupCombobox
          options={[
            {
              value: 'pool',
              label: 'Pool',
              ratio: 0.3,
              comparison: {
                factor: 0.25,
                uniform: true,
                priceCount: 3,
                comparableModels: 2,
                totalModels: 2,
              },
            },
          ]}
          value='pool'
          onValueChange={() => undefined}
        />
      </I18nextProvider>
    )
    fireEvent.click(getTrigger())
    const option = getCommandItem('Pool')
    const ownCheck = option.querySelector(':scope > svg.lucide-check')
    const builtInTick = option.lastElementChild

    expect(option).toHaveClass('[&>svg:last-child]:hidden')
    expect(builtInTick).toBeInstanceOf(SVGSVGElement)
    expect(builtInTick).not.toBe(ownCheck)
    expect(ownCheck).toHaveClass('opacity-100')
  })
  test('does not present an internal billing coefficient as a customer discount', () => {
    render(<Harness initialValue='vip' />)
    expect(screen.queryByText('3x')).not.toBeInTheDocument()
    fireEvent.click(getTrigger())
    expect(screen.queryByText('1x')).not.toBeInTheDocument()
    expect(screen.queryByText('3x')).not.toBeInTheDocument()
  })
  test('uses the compact table capsules in the selected group and dropdown options', () => {
    setReducedMotion(false)
    render(<Harness initialValue='auto' />)

    const trigger = getTrigger()
    expect(trigger).toHaveAttribute('aria-expanded', 'false')
    expect(trigger).toHaveAttribute('data-auto-group-effect', 'trigger')
    expect(trigger).not.toHaveClass('bg-linear-to-r', 'overflow-hidden')
    expect(trigger).toHaveClass('overflow-visible')

    const triggerFlowBorder = trigger.querySelector<HTMLElement>(
      '[data-auto-group-flow-border]'
    )
    expect(triggerFlowBorder).toHaveAttribute('aria-hidden', 'true')
    expect(triggerFlowBorder).toHaveClass(
      'pointer-events-none',
      'auto-group-flow-border'
    )

    const triggerRatio = within(trigger)
      .getByText('Auto')
      .closest('[data-slot="badge"]')
    expect(triggerRatio).toHaveTextContent('Auto')
    expect(triggerRatio).not.toHaveTextContent('Ratio')
    expect(triggerRatio).not.toHaveTextContent('x')
    expect(trigger).not.toHaveTextContent('自动')
    expect(triggerRatio).toHaveClass(
      'relative',
      'overflow-visible',
      'rounded-md',
      'h-5',
      'min-w-12'
    )
    expect(
      triggerRatio?.querySelector('[data-auto-group-flow-border]')
    ).toHaveClass('auto-group-flow-border-subtle')

    fireEvent.click(trigger)
    expect(trigger).toHaveAttribute('aria-expanded', 'true')

    const autoOption = getCommandItem('Global automatic routing')
    expect(autoOption).toHaveAttribute('data-auto-group-effect', 'option')
    expect(autoOption).toHaveAttribute('aria-selected', 'true')
    expect(autoOption).not.toHaveClass('bg-linear-to-r')
    expect(autoOption).toHaveClass('overflow-visible')
    expect(
      autoOption.querySelector('[data-auto-group-flow-border]')
    ).toBeInTheDocument()
    const optionRatio = within(autoOption)
      .getByText('Auto')
      .closest('[data-slot="badge"]')
    expect(optionRatio).toHaveTextContent('Auto')
    expect(optionRatio).not.toHaveTextContent('Ratio')
    expect(
      optionRatio?.querySelector('[data-auto-group-flow-border]')
    ).toHaveClass('auto-group-flow-border-subtle')

    const defaultOption = getCommandItem('User group')
    expect(defaultOption).not.toHaveAttribute('data-auto-group-effect')
    expect(defaultOption.querySelector('[data-auto-group-flow-border]')).toBe(
      null
    )
    expect(within(defaultOption).queryByText('1x')).not.toBeInTheDocument()
  })

  test('keeps search and selection behavior while leaving normal groups unstyled', async () => {
    setReducedMotion(false)
    const { container } = render(<Harness initialValue='auto' />)

    const trigger = getTrigger()
    fireEvent.click(trigger)

    fireEvent.input(screen.getByPlaceholderText('Search...'), {
      target: { value: 'vip' },
    })

    const visibleOptions = [
      ...document.querySelectorAll<HTMLElement>('[data-slot="command-item"]'),
    ]
    expect(
      visibleOptions.some((option) =>
        option.textContent?.includes('Global automatic routing')
      )
    ).toBe(false)
    const vipOption = getCommandItem('Priority group')
    fireEvent.click(vipOption)

    expect(within(container).getByTestId('selected-group')).toHaveTextContent(
      'vip'
    )
    expect(trigger).toHaveAttribute('aria-expanded', 'false')
    expect(trigger).not.toHaveAttribute('data-auto-group-effect')
    expect(trigger.querySelector('[data-auto-group-flow-border]')).toBe(null)
  })

  test('preserves the static Auto treatment but omits moving layers for reduced motion', async () => {
    setReducedMotion(true)
    render(<Harness initialValue='auto' />)

    const trigger = getTrigger()
    expect(trigger).toHaveAttribute('data-auto-group-effect', 'trigger')
    expect(trigger.querySelector('[data-auto-group-flow-border]')).toBe(null)
    expect(within(trigger).getByText('Auto')).toBeInTheDocument()

    fireEvent.click(trigger)
    const autoOption = getCommandItem('Global automatic routing')
    expect(autoOption).toHaveAttribute('data-auto-group-effect', 'option')
    expect(autoOption.querySelector('[data-auto-group-flow-border]')).toBe(null)
    expect(within(autoOption).getByText('Auto')).toBeInTheDocument()
    setReducedMotion(false)
  })
})

describe('API key group combobox compact size', () => {
  test('a compact trigger shows only the group name while the list keeps descriptions', () => {
    render(
      <I18nextProvider i18n={i18n}>
        <ApiKeyGroupCombobox
          size='compact'
          options={options}
          value='vip'
          aria-label='Change group for codex'
          onValueChange={() => undefined}
        />
      </I18nextProvider>
    )
    const trigger = screen.getByRole('combobox', {
      name: 'Change group for codex',
    })
    expect(trigger).toHaveTextContent(/^vip$/)
    expect(trigger).toHaveClass('h-8')
    fireEvent.click(trigger)
    expect(getCommandItem('vip')).toHaveTextContent('Priority group')
  })
  test('a compact trigger names a group that is no longer offered', () => {
    render(
      <I18nextProvider i18n={i18n}>
        <ApiKeyGroupCombobox
          size='compact'
          options={options}
          value='retired'
          onValueChange={() => undefined}
        />
      </I18nextProvider>
    )
    expect(getTrigger()).toHaveTextContent(/^retired$/)
  })
  test('a compact trigger without a group asks for one', () => {
    render(
      <I18nextProvider i18n={i18n}>
        <ApiKeyGroupCombobox
          size='compact'
          options={options}
          value=''
          onValueChange={() => undefined}
        />
      </I18nextProvider>
    )
    expect(getTrigger()).toHaveTextContent('Select a group')
  })
})

const RATIO_HINT =
  'Ratio 1 means usage worth $1 at official prices costs about ¥1. The lower the ratio, the less you pay.'

function renderSingleGroup(ratio: number | string, value = 'free') {
  render(
    <I18nextProvider i18n={i18n}>
      <ApiKeyGroupCombobox
        options={[{ value, label: value, desc: 'Single group', ratio }]}
        value={value}
        onValueChange={() => undefined}
      />
    </I18nextProvider>
  )
}

describe('API key group combobox ratio', () => {
  afterEach(() => {
    useSystemConfigStore
      .getState()
      .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
  })

  test('an option shows its ratio as neutral text on the name line, where the name truncates first', () => {
    render(<Harness initialValue='vip' />)
    fireEvent.click(getTrigger())
    const option = getCommandItem('Priority group')
    const name = within(option).getByText('vip')
    const ratio = within(option)
      .getByText('Ratio: 3')
      .closest('[data-slot="badge"]')
    expect(ratio?.parentElement).toBe(name.parentElement)
    expect(name).toHaveClass('min-w-0', 'truncate')
    expect(ratio).toHaveClass('shrink-0', 'text-muted-foreground')
  })

  test('the default trigger shows the selected ratio beside the group name', () => {
    render(<Harness initialValue='vip' />)
    const ratio = within(getTrigger()).getByText('Ratio: 3')
    expect(ratio.closest('[data-slot="badge"]')?.parentElement).toBe(
      within(getTrigger()).getByText('vip').parentElement
    )
  })

  test('a compact trigger leaves out the ratio that its options show', () => {
    render(
      <I18nextProvider i18n={i18n}>
        <ApiKeyGroupCombobox
          size='compact'
          options={options}
          value='vip'
          onValueChange={() => undefined}
        />
      </I18nextProvider>
    )
    expect(getTrigger()).not.toHaveTextContent('Ratio')
    fireEvent.click(getTrigger())
    expect(getCommandItem('Priority group')).toHaveTextContent('Ratio: 3')
  })

  test.each(['自动', 1])(
    'the Auto group shows no ratio when the server sends %s',
    (ratio) => {
      renderSingleGroup(ratio, 'auto')
      expect(getTrigger()).not.toHaveTextContent('Ratio')
      fireEvent.click(getTrigger())
      expect(getCommandItem('Single group')).not.toHaveTextContent('Ratio')
    }
  )

  test.each([
    { ratio: 0, expected: 'Ratio: 0' },
    { ratio: 0.125, expected: 'Ratio: 0.125' },
  ])('a ratio of $ratio shows as $expected', (testCase) => {
    renderSingleGroup(testCase.ratio)
    expect(getTrigger()).toHaveTextContent(testCase.expected)
    fireEvent.click(getTrigger())
    expect(getCommandItem('Single group')).toHaveTextContent(testCase.expected)
  })

  test('explains ratio 1 below the scrolling list when $1 of quota shows as ¥1', () => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 1,
      },
    })
    render(<Harness initialValue='vip' />)
    fireEvent.click(getTrigger())
    const hint = screen.getByText(RATIO_HINT)
    expect(hint.closest('[data-slot="command-list"]')).toBe(null)
  })

  test('caps the dropdown at the available height so only the option list shrinks', () => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: 'CNY',
        usdExchangeRate: 1,
      },
    })
    render(<Harness initialValue='vip' />)
    fireEvent.click(getTrigger())
    const popup = document.querySelector('[data-slot="popover-content"]')
    expect(popup).toHaveClass('max-h-(--available-height)', 'flex-col')
    expect(popup?.querySelector('[data-slot="command"]')).toHaveClass('min-h-0')
    expect(popup?.querySelector('[data-slot="command-list"]')).toHaveClass(
      'max-h-[360px]',
      'overflow-y-auto'
    )
    expect(screen.getByText(RATIO_HINT)).toHaveClass('shrink-0')
  })

  test.each([
    { quotaDisplayType: 'USD' as const, usdExchangeRate: 1 },
    { quotaDisplayType: 'CNY' as const, usdExchangeRate: 7.3 },
  ])(
    'leaves out the ratio hint for $quotaDisplayType at $usdExchangeRate per dollar',
    (currency) => {
      useSystemConfigStore.getState().setConfig({
        currency: { ...DEFAULT_CURRENCY_CONFIG, ...currency },
      })
      render(<Harness initialValue='vip' />)
      fireEvent.click(getTrigger())
      expect(getCommandItem('Priority group')).toBeInTheDocument()
      expect(screen.queryByText(RATIO_HINT)).not.toBeInTheDocument()
    }
  )
})
