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
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { ModelGroupSelector } from '@/components/model-group-selector'

const groups = [
  { value: 'auto', label: 'auto', ratio: '自动' },
  { value: 'budget', label: 'budget', ratio: 0.125 },
]

const desktopWidth = window.innerWidth

function setWindowWidth(width: number) {
  Object.defineProperty(window, 'innerWidth', {
    configurable: true,
    value: width,
  })
}

async function openGroupList() {
  const user = userEvent.setup()
  render(
    <ModelGroupSelector
      selectedModel='gpt-test'
      models={[{ value: 'gpt-test', label: 'gpt-test' }]}
      onModelChange={vi.fn()}
      selectedGroup='budget'
      groups={groups}
      onGroupChange={vi.fn()}
    />
  )
  await user.click(screen.getByRole('combobox'))
}

afterEach(() => {
  setWindowWidth(desktopWidth)
})

describe('model group selector group ratios', () => {
  it('shows a numeric ratio on its own line under the group name on desktop', async () => {
    await openGroupList()
    const budget = await screen.findByRole('button', { name: /^budget/ })
    const ratio = screen
      .getByText('Ratio: 0.125')
      .closest('[data-slot="badge"]')
    expect(ratio?.parentElement).toBe(budget)
    expect(budget).toHaveClass('flex-col')
    expect(
      within(budget).getByText('budget').parentElement
    ).not.toContainElement(ratio as HTMLElement)
  })

  it('shows a numeric ratio beside the group name on mobile, where the name truncates first', async () => {
    setWindowWidth(390)
    await openGroupList()
    const budget = await screen.findByRole('button', { name: /^budget/ })
    const name = within(budget).getByText('budget')
    const ratio = within(budget)
      .getByText('Ratio: 0.125')
      .closest('[data-slot="badge"]')
    expect(budget).not.toHaveClass('flex-col')
    expect(ratio?.parentElement).toBe(name.parentElement)
    expect(name).toHaveClass('min-w-0', 'truncate')
    expect(ratio).toHaveClass('shrink-0')
    expect(budget.lastElementChild?.tagName.toLowerCase()).toBe('svg')
  })

  it('shows no ratio for the Auto group', async () => {
    await openGroupList()
    const auto = await screen.findByRole('button', { name: /^auto/ })
    expect(auto).not.toHaveTextContent('Ratio')
  })
})
