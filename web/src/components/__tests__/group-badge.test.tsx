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
import { act, render, screen } from '@testing-library/react'
import i18next from 'i18next'
import { describe, expect, it } from 'vitest'

import { GroupRatioBadge } from '@/components/group-badge'

describe('group ratio badge', () => {
  it('follows each interface language without rounding and falls back for an invalid one', async () => {
    const cases = [
      { language: 'zhCN', expected: 'Ratio: 0.125' },
      { language: 'zhTW', expected: 'Ratio: 0.125' },
      { language: 'en', expected: 'Ratio: 0.125' },
      { language: 'fr', expected: 'Ratio: 0,125' },
      { language: 'ja', expected: 'Ratio: 0.125' },
      { language: 'ru', expected: 'Ratio: 0,125' },
      { language: 'vi', expected: 'Ratio: 0,125' },
      { language: 'invalid_locale_!', expected: 'Ratio: 0.125' },
    ]
    render(<GroupRatioBadge ratio={0.125} />)
    try {
      for (const testCase of cases) {
        // A resource makes i18next resolve to the code under test.
        i18next.addResource(
          testCase.language,
          'translation',
          'Ratio: {{value}}',
          'Ratio: {{value}}'
        )
        await act(() => i18next.changeLanguage(testCase.language))
        expect(screen.getByText(testCase.expected)).toBeInTheDocument()
      }
    } finally {
      await act(() => i18next.changeLanguage('en'))
      for (const testCase of cases) {
        if (testCase.language !== 'en') {
          i18next.removeResourceBundle(testCase.language, 'translation')
        }
      }
      delete i18next.getResourceBundle('en', 'translation')['Ratio: {{value}}']
    }
  })

  it('shows a zero ratio', () => {
    render(<GroupRatioBadge ratio={0} />)
    expect(screen.getByText('Ratio: 0')).toBeInTheDocument()
  })

  it.each([
    Number.NaN,
    Number.POSITIVE_INFINITY,
    '自动',
    '0.5',
    null,
    undefined,
  ])('shows nothing for the non-numeric or non-finite ratio %s', (ratio) => {
    const { container } = render(<GroupRatioBadge ratio={ratio} />)
    expect(container).toBeEmptyDOMElement()
  })
})
