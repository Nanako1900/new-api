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
import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { getPricing } from '@/features/pricing/api'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'
import {
  EMPTY_ONBOARDING_PROGRESS,
  useOnboardingStore,
} from '@/stores/onboarding-store'

import type { CCSwitchKey } from '../../../lib/cc-switch-defaults'
import { CCSwitchDialog } from '../cc-switch-dialog'

// The price list is the network boundary; tests seed it in the query cache
// and only reach this mock when they leave the cache empty on purpose.
vi.mock('@/features/pricing/api', () => ({ getPricing: vi.fn() }))

let queryClient: QueryClient

beforeEach(() => {
  queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity } },
  })
})

afterEach(() => {
  queryClient.clear()
  useAuthStore.getState().auth.setUser(null)
  useOnboardingStore.setState({ progress: {}, run: null })
  vi.restoreAllMocks()
  vi.mocked(getPricing).mockReset()
})

// The live site's groups each serve one model family; `其他` serves none
// that a CC Switch client runs.
const PRICING = [
  { model_name: 'claude-haiku-5-5', enable_groups: ['Claude Max'] },
  { model_name: 'claude-opus-5-5', enable_groups: ['Claude Max', 'Kiro 企业'] },
  {
    model_name: 'claude-sonnet-5-5',
    enable_groups: ['Claude Max', 'Kiro 企业'],
  },
  { model_name: 'deepseek-flash', enable_groups: ['其他'] },
  { model_name: 'gemini-3.8-flash', enable_groups: ['Gemini Ultra'] },
  { model_name: 'gemini-4-neon', enable_groups: ['Gemini Ultra'] },
  { model_name: 'gpt-6-astra', enable_groups: ['GPT Pro号池'] },
  { model_name: 'gpt-6.1-sol', enable_groups: ['GPT Pro号池'] },
]

const CLAUDE_KEY: CCSwitchKey = { group: 'Claude Max' }
const GPT_KEY: CCSwitchKey = { group: 'GPT Pro号池' }
const GEMINI_KEY: CCSwitchKey = { group: 'Gemini Ultra' }
// An Auto key that reaches every family, so every client can be picked.
const EVERY_FAMILY_KEY: CCSwitchKey = {
  group: 'auto',
  auto_groups: ['Claude Max', 'GPT Pro号池', 'Gemini Ultra'],
}

function renderDialog(
  apiKey: CCSwitchKey | null,
  pricing: unknown[] | null = PRICING
) {
  if (pricing) {
    queryClient.setQueryData(['pricing'], { success: true, data: pricing })
  }
  render(
    <QueryClientProvider client={queryClient}>
      <CCSwitchDialog
        open
        onOpenChange={vi.fn()}
        tokenKey='test-only'
        apiKey={apiKey}
      />
    </QueryClientProvider>
  )
}

const ANTIGRAVITY = 'Antigravity (Gemini)'
const ANTIGRAVITY_HINT =
  'Antigravity starts from the terminal button on its CC Switch card. Running agy on its own still signs in with Google.'
const CODEX_GEMINI_NOTE =
  'After importing, quit Codex completely, open it again and start a new chat. Gemini is then in its model menu.'
const CODEX_GEMINI_SIGNED_IN =
  'Signed in to ChatGPT: the easiest way is to sign out and follow "Not signed in" below. To stay signed in, turn on Settings > App config > Codex > Keep official login for direct switches in CC Switch before importing.'
const CODEX_GEMINI_MODEL_DISCOVERY =
  "If the menu still shows GPT, add the line api_key_model_discovery = true under [features] in Codex's config.toml, then reopen Codex."
const CODEX_GEMINI_COPY_PROMPT = '(Click to copy a prompt and let AI do it)'
const CODEX_GEMINI_NOT_SIGNED_IN =
  'Not signed in: if Codex asks you to sign in, choose Sign in another way > Gateway or custom provider.'
// A key Codex can run on either GPT or Gemini; Codex starts on GPT.
const GPT_AND_GEMINI_KEY: CCSwitchKey = {
  group: 'auto',
  auto_groups: ['Gemini Ultra', 'GPT Pro号池'],
}

function primaryModel() {
  return screen.getByRole('combobox', { name: 'Primary Model' })
}

function nameInput() {
  return screen.getByRole('textbox', { name: 'Name (editable)' })
}

async function choosePrimaryModel(model: string) {
  const user = userEvent.setup()
  await user.click(primaryModel())
  await user.click(await screen.findByRole('option', { name: model }))
  await waitFor(() => expect(primaryModel()).toHaveValue(model))
}

async function listedModels(app: string) {
  const user = userEvent.setup()
  await user.click(screen.getByRole('radio', { name: app }))
  await user.click(primaryModel())
  await screen.findByRole('listbox')
  return screen.getAllByRole('option').map((option) => option.textContent)
}

describe('CC Switch client picked by the key group', () => {
  it('picks Claude and fills every Claude field for a Claude group key', () => {
    renderDialog(CLAUDE_KEY)

    expect(screen.getByRole('radio', { name: 'Claude' })).toBeChecked()
    expect(nameInput()).toHaveValue('MeowAPI Claude')
    expect(primaryModel()).toHaveValue('claude-opus-5-5')
    expect(screen.getByRole('combobox', { name: 'Haiku Model' })).toHaveValue(
      'claude-haiku-5-5'
    )
    expect(screen.getByRole('combobox', { name: 'Sonnet Model' })).toHaveValue(
      'claude-sonnet-5-5'
    )
    expect(screen.getByRole('combobox', { name: 'Opus Model' })).toHaveValue(
      'claude-opus-5-5'
    )
  })

  it('picks Codex on the newest GPT sol model for a GPT group key', () => {
    renderDialog(GPT_KEY)

    expect(screen.getByRole('radio', { name: 'Codex' })).toBeChecked()
    expect(nameInput()).toHaveValue('MeowAPI Codex')
    expect(primaryModel()).toHaveValue('gpt-6.1-sol')
  })

  it('picks Gemini on the newest neon model for a Gemini group key', () => {
    renderDialog(GEMINI_KEY)

    expect(screen.getByRole('radio', { name: 'Gemini' })).toBeChecked()
    expect(nameInput()).toHaveValue('MeowAPI Gemini')
    expect(primaryModel()).toHaveValue('gemini-4-neon')
    expect(
      screen.queryByRole('combobox', { name: 'Haiku Model' })
    ).not.toBeInTheDocument()
    expect(screen.queryByText(ANTIGRAVITY_HINT)).not.toBeInTheDocument()
  })

  it('grays out the clients the key group has no models for and says why', () => {
    renderDialog(GPT_KEY)

    for (const app of ['Claude', 'Gemini', ANTIGRAVITY]) {
      expect(screen.getByRole('radio', { name: app })).toHaveAttribute(
        'aria-disabled',
        'true'
      )
    }
    expect(screen.getByRole('radio', { name: 'Codex' })).not.toHaveAttribute(
      'aria-disabled',
      'true'
    )
    expect(screen.getByRole('radiogroup')).toHaveAccessibleDescription(
      'Not available with this key: Claude, Gemini, Antigravity (Gemini). Its group has no models for them.'
    )
  })

  it('grays out only Claude for a Gemini group key', () => {
    renderDialog(GEMINI_KEY)

    expect(screen.getByRole('radio', { name: 'Claude' })).toHaveAttribute(
      'aria-disabled',
      'true'
    )
    for (const app of ['Codex', 'Gemini', ANTIGRAVITY]) {
      expect(screen.getByRole('radio', { name: app })).not.toHaveAttribute(
        'aria-disabled',
        'true'
      )
    }
    expect(screen.getByRole('radiogroup')).toHaveAccessibleDescription(
      'Not available with this key: Claude. Its group has no models for them.'
    )
  })

  it('lets a Gemini group key use Codex on its Gemini models, starting on the newest neon', async () => {
    renderDialog(GEMINI_KEY)

    await userEvent.setup().click(screen.getByRole('radio', { name: 'Codex' }))

    expect(screen.getByRole('radio', { name: 'Codex' })).toBeChecked()
    expect(primaryModel()).toHaveValue('gemini-4-neon')
    expect(await listedModels('Codex')).toEqual([
      'gemini-3.8-flash',
      'gemini-4-neon',
    ])
  })

  it('keeps Codex on GPT and lists GPT models before Gemini ones for a key with both', async () => {
    renderDialog({
      group: 'auto',
      auto_groups: ['Gemini Ultra', 'GPT Pro号池'],
    })

    expect(screen.getByRole('radio', { name: 'Codex' })).toBeChecked()
    expect(primaryModel()).toHaveValue('gpt-6.1-sol')
    expect(await listedModels('Codex')).toEqual([
      'gpt-6-astra',
      'gpt-6.1-sol',
      'gemini-3.8-flash',
      'gemini-4-neon',
    ])
  })

  it('names the Antigravity import and explains how it starts when Antigravity is picked', async () => {
    renderDialog(GEMINI_KEY)

    await userEvent
      .setup()
      .click(screen.getByRole('radio', { name: ANTIGRAVITY }))

    expect(nameInput()).toHaveValue('MeowAPI Antigravity')
    expect(primaryModel()).toHaveValue('gemini-4-neon')
    expect(screen.getByText(ANTIGRAVITY_HINT)).toBeVisible()
  })

  it('lets the four client options wrap onto a second line in a narrow dialog', () => {
    renderDialog(EVERY_FAMILY_KEY)

    expect(screen.getAllByRole('radio')).toHaveLength(4)
    expect(screen.getByRole('radiogroup')).toHaveClass('flex-wrap')
  })

  it('takes the models of every group of an Auto key', () => {
    renderDialog({ group: 'auto', auto_groups: ['Kiro 企业', 'GPT Pro号池'] })

    expect(screen.getByRole('radio', { name: 'Claude' })).toBeChecked()
    expect(screen.getByRole('radio', { name: 'Codex' })).not.toHaveAttribute(
      'aria-disabled',
      'true'
    )
    expect(screen.getByRole('radio', { name: 'Gemini' })).toHaveAttribute(
      'aria-disabled',
      'true'
    )
    expect(primaryModel()).toHaveValue('claude-opus-5-5')
  })

  it("uses the user's own group for a key without a group", () => {
    useAuthStore.getState().auth.setUser({
      id: 7,
      username: 'cat',
      group: 'Gemini Ultra',
    } as AuthUser)
    renderDialog({ group: '' })

    expect(screen.getByRole('radio', { name: 'Gemini' })).toBeChecked()
  })

  it("narrows the models to the key's model limits", async () => {
    renderDialog({
      ...GPT_KEY,
      model_limits_enabled: true,
      model_limits: 'gpt-6-astra',
    })

    expect(primaryModel()).toHaveValue('gpt-6-astra')
    expect(await listedModels('Codex')).toEqual(['gpt-6-astra'])
  })

  it('disables every client and the import when the key group has no supported model', () => {
    renderDialog({ group: '其他' })

    for (const app of ['Claude', 'Codex', 'Gemini', ANTIGRAVITY]) {
      expect(screen.getByRole('radio', { name: app })).toHaveAttribute(
        'aria-disabled',
        'true'
      )
    }
    expect(
      screen.getByRole('button', { name: 'Open CC Switch' })
    ).toBeDisabled()
    expect(screen.getByRole('radiogroup')).toHaveAccessibleDescription(
      "This key's group has no Claude, GPT or Gemini models. Change its group in the key list first."
    )
  })

  it("offers the user's models without graying out when the price list fails", async () => {
    vi.mocked(getPricing).mockRejectedValue(new Error('offline'))
    queryClient.setQueryData(['user-models-ccswitch'], {
      success: true,
      data: ['claude-opus-5-5', 'gpt-6.1-sol', 'gemini-4-neon'],
    })
    renderDialog(GPT_KEY, null)

    await waitFor(() => expect(primaryModel()).toHaveValue('claude-opus-5-5'))
    expect(screen.getByRole('radio', { name: 'Claude' })).toBeChecked()
    for (const app of ['Claude', 'Codex', 'Gemini', ANTIGRAVITY]) {
      expect(screen.getByRole('radio', { name: app })).not.toHaveAttribute(
        'aria-disabled',
        'true'
      )
    }
  })
})

describe('CC Switch link', () => {
  it('opens the CC Switch link with the defaults and records the import for the user', async () => {
    useAuthStore
      .getState()
      .auth.setUser({ id: 7, username: 'cat', role: 1 } as AuthUser)
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    renderDialog(CLAUDE_KEY)
    const user = userEvent.setup()

    await user.click(screen.getByRole('button', { name: 'Open CC Switch' }))

    const url = new URL(String(open.mock.calls[0][0]))
    expect(url.searchParams.get('model')).toBe('claude-opus-5-5')
    expect(url.searchParams.get('haikuModel')).toBe('claude-haiku-5-5')
    expect(useOnboardingStore.getState().progress['7']).toEqual({
      ...EMPTY_ONBOARDING_PROGRESS,
      imported: true,
    })
  })

  it('sends Gemini CLI the site root, without a version path', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    renderDialog(GEMINI_KEY)
    const user = userEvent.setup()

    await user.click(screen.getByRole('button', { name: 'Open CC Switch' }))

    const url = new URL(String(open.mock.calls[0][0]))
    expect(url.searchParams.get('app')).toBe('gemini')
    expect(url.searchParams.get('name')).toBe('MeowAPI Gemini')
    expect(url.searchParams.get('endpoint')).toBe(window.location.origin)
    expect(url.searchParams.get('apiKey')).toBe('sk-test-only')
    expect(url.searchParams.get('model')).toBe('gemini-4-neon')
    expect(url.searchParams.get('enabled')).toBe('true')
  })

  it.each([
    ['GPT', GPT_KEY, 'gpt-6.1-sol', 'MeowAPI Codex'],
    ['Gemini', GEMINI_KEY, 'gemini-4-neon', 'MeowAPI Codex Gemini'],
  ])(
    'sends Codex the /v1 endpoint and the model ID when it runs a %s model',
    async (_family, key, model, name) => {
      const open = vi.spyOn(window, 'open').mockReturnValue(null)
      renderDialog(key)
      const user = userEvent.setup()
      await user.click(screen.getByRole('radio', { name: 'Codex' }))

      await user.click(screen.getByRole('button', { name: 'Open CC Switch' }))

      const url = new URL(String(open.mock.calls[0][0]))
      expect(url.searchParams.get('app')).toBe('codex')
      expect(url.searchParams.get('name')).toBe(name)
      expect(url.searchParams.get('endpoint')).toBe(
        `${window.location.origin}/v1`
      )
      expect(url.searchParams.get('model')).toBe(model)
      expect(url.searchParams.get('enabled')).toBe('true')
      expect(url.searchParams.has('apiFormat')).toBe(false)
    }
  )

  it('sends Antigravity as agy in the Gemini format with the High display name and no enable flag', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    renderDialog(GEMINI_KEY)
    const user = userEvent.setup()
    await user.click(screen.getByRole('radio', { name: ANTIGRAVITY }))

    await user.click(screen.getByRole('button', { name: 'Open CC Switch' }))

    const url = new URL(String(open.mock.calls[0][0]))
    expect(url.searchParams.get('app')).toBe('agy')
    expect(url.searchParams.get('name')).toBe('MeowAPI Antigravity')
    expect(url.searchParams.get('endpoint')).toBe(window.location.origin)
    expect(url.searchParams.get('apiKey')).toBe('sk-test-only')
    expect(url.searchParams.get('model')).toBe('Gemini 4 Neon (High)')
    expect(url.searchParams.get('apiFormat')).toBe('gemini_native')
    expect(url.searchParams.has('enabled')).toBe(false)
  })
})

describe('CC Switch model selection', () => {
  it.each([
    ['Claude', 'claude-sonnet-5-5'],
    ['Codex', 'gpt-6-astra'],
    ['Gemini', 'gemini-3.8-flash'],
    [ANTIGRAVITY, 'gemini-3.8-flash'],
  ])(
    'opens %s models outside the clipping dialog and keeps the dialog open after selection',
    async (app, option) => {
      renderDialog(EVERY_FAMILY_KEY)
      const user = userEvent.setup()
      await user.click(screen.getByRole('radio', { name: app }))
      const input = primaryModel()

      await user.click(input)

      expect(input).toHaveAttribute('aria-expanded', 'true')
      const list = await screen.findByRole('listbox')
      const dialog = screen.getByRole('dialog', { name: 'Import to CC Switch' })
      // The dialog is translated and clips overflow. Its popup must escape
      // that containing block to remain aligned and fully visible.
      expect(dialog).not.toContainElement(list)
      await user.click(screen.getByRole('option', { name: option }))
      await waitFor(() => expect(input).toHaveValue(option))
      expect(input).toHaveAttribute('aria-expanded', 'false')
      expect(dialog).toBeVisible()
    }
  )

  it.each([
    ['Claude', ['claude-haiku-5-5', 'claude-opus-5-5', 'claude-sonnet-5-5']],
    [
      'Codex',
      ['gemini-3.8-flash', 'gemini-4-neon', 'gpt-6-astra', 'gpt-6.1-sol'],
    ],
    ['Gemini', ['gemini-3.8-flash', 'gemini-4-neon']],
    [ANTIGRAVITY, ['gemini-3.8-flash', 'gemini-4-neon']],
  ])('lists only the models %s can run', async (app, expected) => {
    renderDialog(EVERY_FAMILY_KEY)

    expect((await listedModels(app)).sort()).toEqual(expected)
  })

  it('filters model names and supports keyboard selection and Escape without closing the dialog', async () => {
    renderDialog(CLAUDE_KEY)
    const user = userEvent.setup()
    const input = primaryModel()
    await user.click(input)
    await user.clear(input)
    await user.type(input, 'sonnet')

    expect(
      screen.queryByRole('option', { name: 'claude-opus-5-5' })
    ).not.toBeInTheDocument()
    expect(
      screen.getByRole('option', { name: 'claude-sonnet-5-5' })
    ).toBeVisible()
    await user.keyboard('{ArrowDown}{Enter}')
    await waitFor(() => expect(input).toHaveValue('claude-sonnet-5-5'))
    await user.click(input)
    await user.keyboard('{Escape}')

    expect(input).toHaveValue('claude-sonnet-5-5')
    expect(input).toHaveAttribute('aria-expanded', 'false')
    expect(screen.getByRole('dialog')).toBeVisible()
  })

  it('shows an empty result while the price list loads and updates an open dropdown when it arrives', async () => {
    vi.mocked(getPricing).mockReturnValue(new Promise(() => {}))
    renderDialog(CLAUDE_KEY, null)
    const user = userEvent.setup()
    const input = primaryModel()
    await user.click(screen.getByRole('button', { name: 'Primary Model' }))

    expect(await screen.findByText('No models found')).toBeVisible()
    await act(async () => {
      queryClient.setQueryData(['pricing'], { success: true, data: PRICING })
    })
    await user.click(
      await screen.findByRole('option', { name: 'claude-sonnet-5-5' })
    )
    await waitFor(() => expect(input).toHaveValue('claude-sonnet-5-5'))
  })

  it('lets users edit the provider name without opening a model dropdown', async () => {
    renderDialog(CLAUDE_KEY)
    const user = userEvent.setup()
    const input = nameInput()

    await user.clear(input)
    await user.type(input, 'Development')

    expect(input).toHaveValue('Development')
    expect(screen.queryByRole('listbox')).not.toBeInTheDocument()
  })
})

describe('CC Switch provider name', () => {
  it.each(['Claude', 'Codex', 'Gemini', ANTIGRAVITY])(
    'labels the name field as editable, with no note under it, for %s',
    async (app) => {
      renderDialog(EVERY_FAMILY_KEY)

      await userEvent.setup().click(screen.getByRole('radio', { name: app }))

      expect(nameInput()).not.toHaveAccessibleDescription()
    }
  )

  it('switches the default Codex name between GPT and Gemini as the primary model changes', async () => {
    renderDialog(GPT_AND_GEMINI_KEY)
    expect(nameInput()).toHaveValue('MeowAPI Codex')

    await choosePrimaryModel('gemini-4-neon')
    expect(nameInput()).toHaveValue('MeowAPI Codex Gemini')
    expect(nameInput()).toHaveAttribute('placeholder', 'MeowAPI Codex Gemini')

    await choosePrimaryModel('gpt-6-astra')
    expect(nameInput()).toHaveValue('MeowAPI Codex')
    expect(nameInput()).toHaveAttribute('placeholder', 'MeowAPI Codex')
  })

  it('keeps a name the user typed when the Codex primary model changes to Gemini', async () => {
    renderDialog(GPT_AND_GEMINI_KEY)
    const user = userEvent.setup()
    await user.clear(nameInput())
    await user.type(nameInput(), 'Work')

    await choosePrimaryModel('gemini-4-neon')

    expect(nameInput()).toHaveValue('Work')
    expect(nameInput()).toHaveAttribute('placeholder', 'MeowAPI Codex Gemini')
  })

  it.each([
    ['an empty name', 'Claude', CLAUDE_KEY, '', 'MeowAPI Claude'],
    ['a name of spaces', 'Codex', GEMINI_KEY, '   ', 'MeowAPI Codex Gemini'],
    ['a name with outer spaces', 'Claude', CLAUDE_KEY, '  Work  ', 'Work'],
  ])(
    'imports %s for %s under its trimmed name or the default',
    async (_case, app, key, typed, expected) => {
      const open = vi.spyOn(window, 'open').mockReturnValue(null)
      renderDialog(key)
      const user = userEvent.setup()
      await user.click(screen.getByRole('radio', { name: app }))
      await user.clear(nameInput())
      if (typed) await user.type(nameInput(), typed)

      await user.click(screen.getByRole('button', { name: 'Open CC Switch' }))

      const url = new URL(String(open.mock.calls[0][0]))
      expect(url.searchParams.get('name')).toBe(expected)
    }
  )
})

describe('Codex Gemini model menu note', () => {
  it('shows the restart sentence when Codex runs a Gemini model', async () => {
    renderDialog(GEMINI_KEY)

    await userEvent.setup().click(screen.getByRole('radio', { name: 'Codex' }))

    expect(screen.getByText(CODEX_GEMINI_NOTE)).toBeVisible()
  })

  it('lists the signed-in and not-signed-in steps, in that order, when Codex runs a Gemini model', async () => {
    renderDialog(GEMINI_KEY)

    await userEvent.setup().click(screen.getByRole('radio', { name: 'Codex' }))

    expect(
      screen.getAllByRole('listitem').map((item) => item.textContent)
    ).toEqual([
      `${CODEX_GEMINI_SIGNED_IN} ${CODEX_GEMINI_MODEL_DISCOVERY} ${CODEX_GEMINI_COPY_PROMPT}`,
      CODEX_GEMINI_NOT_SIGNED_IN,
    ])
  })

  it('ends the signed-in step with a copy-prompt button named by its text when Codex runs a Gemini model', async () => {
    renderDialog(GEMINI_KEY)

    await userEvent.setup().click(screen.getByRole('radio', { name: 'Codex' }))

    const signedInStep = screen.getAllByRole('listitem')[0]
    const copyPrompt = within(signedInStep).getByRole('button', {
      name: CODEX_GEMINI_COPY_PROMPT,
    })
    expect(copyPrompt).toHaveAttribute('type', 'button')
    expect(signedInStep.lastElementChild).toBe(copyPrompt)
  })

  it('lets the copy-prompt button text wrap within a narrow dialog', async () => {
    renderDialog(GEMINI_KEY)

    await userEvent.setup().click(screen.getByRole('radio', { name: 'Codex' }))

    expect(
      screen.getByRole('button', { name: CODEX_GEMINI_COPY_PROMPT })
    ).toHaveClass('size-auto', 'max-w-full', 'whitespace-normal')
  })

  it.each(['clicked', 'focused and activated with Enter'])(
    'copies the one-paragraph config prompt without importing when the copy-prompt button is %s',
    async (how) => {
      const open = vi.spyOn(window, 'open').mockReturnValue(null)
      renderDialog(GEMINI_KEY)
      const user = userEvent.setup()
      await user.click(screen.getByRole('radio', { name: 'Codex' }))
      await navigator.clipboard.writeText('')
      const copyPrompt = screen.getByRole('button', {
        name: CODEX_GEMINI_COPY_PROMPT,
      })

      if (how === 'clicked') {
        await user.click(copyPrompt)
      } else {
        act(() => copyPrompt.focus())
        expect(copyPrompt).toHaveFocus()
        await user.keyboard('{Enter}')
      }

      await waitFor(async () =>
        expect(await navigator.clipboard.readText()).toContain(
          'api_key_model_discovery = true'
        )
      )
      expect(await navigator.clipboard.readText()).not.toContain('\n')
      expect(open).not.toHaveBeenCalled()
      expect(
        screen.getByRole('dialog', { name: 'Import to CC Switch' })
      ).toBeVisible()
    }
  )

  it.each([
    ['Codex', GPT_KEY],
    ['Gemini', GEMINI_KEY],
    [ANTIGRAVITY, GEMINI_KEY],
  ])('hides the note for %s on its default model', async (app, key) => {
    renderDialog(key)

    await userEvent.setup().click(screen.getByRole('radio', { name: app }))

    expect(screen.getByRole('radio', { name: app })).toBeChecked()
    expect(screen.queryByText(CODEX_GEMINI_NOTE)).not.toBeInTheDocument()
    expect(screen.queryByRole('listitem')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: CODEX_GEMINI_COPY_PROMPT })
    ).not.toBeInTheDocument()
  })

  it('hides the note when the Codex primary model goes back to GPT', async () => {
    renderDialog(GPT_AND_GEMINI_KEY)
    await choosePrimaryModel('gemini-4-neon')
    expect(screen.getByText(CODEX_GEMINI_NOTE)).toBeVisible()

    await choosePrimaryModel('gpt-6.1-sol')

    expect(screen.queryByText(CODEX_GEMINI_NOTE)).not.toBeInTheDocument()
    expect(screen.queryByRole('listitem')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: CODEX_GEMINI_COPY_PROMPT })
    ).not.toBeInTheDocument()
  })
})
