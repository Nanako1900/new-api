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
import { zodResolver } from '@hookform/resolvers/zod'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useForm } from 'react-hook-form'
import { afterEach, expect, test, vi } from 'vitest'

import { Button } from '@/components/ui/button'
import { Form } from '@/components/ui/form'

import { getChannelConfigurationState } from '../../lib/channel-configuration'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
  type ChannelFormValues,
} from '../../lib/channel-form'
import { channelSchema } from '../../types'
import { ChannelCacheSwitchSubsidySetting } from '../channel-cache-switch-subsidy-setting'

afterEach(cleanup)

function SubsidyForm(props: {
  values?: Partial<ChannelFormValues>
  disabled?: boolean
  onSave: (value: string) => void
}) {
  const form = useForm<ChannelFormValues>({
    resolver: zodResolver(channelFormSchema),
    defaultValues: {
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'CPA channel',
      key: 'test-only',
      models: 'claude-sonnet-4-5-20250929',
      ...props.values,
    },
  })
  return (
    <Form {...form}>
      <form
        onSubmit={form.handleSubmit((value) =>
          props.onSave(
            transformFormDataToCreatePayload(value).channel.settings ?? '{}'
          )
        )}
      >
        <ChannelCacheSwitchSubsidySetting disabled={props.disabled} />
        <Button type='submit'>Save</Button>
      </form>
    </Form>
  )
}

test('new channels keep cache-switch subsidy off and enabling saves defaults cleanly', async () => {
  const user = userEvent.setup()
  const onSave = vi.fn()
  render(<SubsidyForm onSave={onSave} />)

  const toggle = screen.getByRole('switch', {
    name: 'Absorb upstream account-switch cache rebuild cost',
  })
  expect(toggle).not.toBeChecked()
  expect(
    screen.queryByRole('textbox', { name: 'Account ID header' })
  ).not.toBeInTheDocument()

  await user.click(screen.getByRole('button', { name: 'Save' }))
  expect(JSON.parse(onSave.mock.calls[0][0])).not.toHaveProperty(
    'cache_switch_subsidy'
  )

  await user.click(toggle)
  await user.type(
    screen.getByRole('textbox', { name: 'Account ID header' }),
    'X-Custom-Account'
  )
  await user.click(screen.getByRole('button', { name: 'Save' }))
  expect(JSON.parse(onSave.mock.calls[1][0]).cache_switch_subsidy).toEqual({
    enabled: true,
    account_id_header: 'X-Custom-Account',
    require_switch_flag: false,
    include_channel_or_key_switch: true,
    verify_prefix_hash: true,
    ttl_5m_seconds: 280,
    ttl_1h_seconds: 3540,
    min_subsidize_tokens: 1024,
  })
})

test('invalid and standard header names fail validation and mark extra settings invalid', () => {
  for (const badHeader of ['X Bad Header', 'Authorization']) {
    const values: ChannelFormValues = {
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'CPA',
      key: 'test',
      models: 'claude-sonnet-4-5-20250929',
      cache_switch_subsidy_enabled: true,
      cache_switch_account_id_header: badHeader,
    }
    const result = channelFormSchema.safeParse(values)
    expect(result.success).toBe(false)
    const state = getChannelConfigurationState(
      values,
      {
        cache_switch_account_id_header: { type: 'custom', message: 'Invalid' },
      },
      true
    )
    expect(state.blocks.extraSettings).toBe('error')
  }
})

test('existing cache_switch_subsidy config round-trips through the editor', () => {
  const subsidy = {
    enabled: true,
    account_id_header: 'X-CPA-Account-Id',
    switch_flag_header: 'X-CPA-Account-Switched',
    switch_reason_header: 'X-CPA-Switch-Reason',
    require_switch_flag: true,
    include_channel_or_key_switch: false,
    verify_prefix_hash: true,
    ttl_5m_seconds: 260,
    ttl_1h_seconds: 3500,
    min_subsidize_tokens: 2048,
  }
  const channel = channelSchema.parse({
    id: 1,
    name: 'CPA',
    key: '',
    type: 14,
    status: 1,
    created_time: 0,
    test_time: 0,
    response_time: 0,
    balance_updated_time: 0,
    settings: JSON.stringify({ cache_switch_subsidy: subsidy }),
  })
  const values = transformChannelToFormDefaults(channel)
  expect(
    JSON.parse(
      transformFormDataToCreatePayload(values).channel.settings ?? '{}'
    ).cache_switch_subsidy
  ).toEqual(subsidy)
  expect(
    getChannelConfigurationState(values, {}, true).blocks.extraSettings
  ).toBe('configured')
})
