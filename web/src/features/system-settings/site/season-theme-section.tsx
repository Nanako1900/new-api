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
import { useEffect } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import { DateTimePicker } from '@/components/datetime-picker'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Switch } from '@/components/ui/switch'
import { parseSeasonSetting } from '@/lib/meow-season'
import {
  fromPickerDate,
  timeWindowIssue,
  toPickerDate,
} from '@/lib/meow-site-time'

import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const seasonThemeSchema = z
  .object({
    enabled: z.boolean(),
    startsAt: z.string(),
    endsAt: z.string(),
  })
  .superRefine((values, context) => {
    const issue = timeWindowIssue(values.startsAt, values.endsAt)
    if (issue) {
      context.addIssue({
        code: 'custom',
        path: [issue.field],
        message: issue.message,
      })
    }
  })

type SeasonThemeFormValues = z.infer<typeof seasonThemeSchema>

type SeasonThemeSectionProps = {
  /** The saved `MeowSeasonTheme` option; empty means the default (on, by the calendar). */
  defaultValue: string
}

/**
 * MeowAPI: switch the Christmas dress-up (snow, garland, the cat's Santa
 * hat) off, or give it its own start and end.
 */
export function SeasonThemeSection(props: SeasonThemeSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const saved = parseSeasonSetting(props.defaultValue)
  const savedJson = JSON.stringify(saved)
  const form = useForm<SeasonThemeFormValues>({
    resolver: zodResolver(seasonThemeSchema),
    defaultValues: saved,
  })
  const enabled = useWatch({ control: form.control, name: 'enabled' })

  useEffect(() => {
    form.reset(JSON.parse(savedJson) as SeasonThemeFormValues)
  }, [savedJson, form])

  const onSubmit = async (values: SeasonThemeFormValues) => {
    const next = JSON.stringify({
      enabled: values.enabled,
      startsAt: values.startsAt,
      endsAt: values.endsAt,
    })
    if (next === savedJson) return
    await updateOption.mutateAsync({ key: 'MeowSeasonTheme', value: next })
  }

  return (
    <SettingsSection title={t('Seasonal theme')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />
          <FormField
            control={form.control}
            name='enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Show the Christmas theme')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Falling snow, a garland across the top of the page and a Santa hat on the cat. Turn it off and none of it shows, whatever the date.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                    disabled={updateOption.isPending}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />

          {enabled && (
            <>
              <FormField
                control={form.control}
                name='startsAt'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Starts (Beijing time)')}</FormLabel>
                    <FormControl>
                      <DateTimePicker
                        value={toPickerDate(field.value)}
                        onChange={(date) =>
                          field.onChange(fromPickerDate(date))
                        }
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='endsAt'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Ends (Beijing time)')}</FormLabel>
                    <FormControl>
                      <DateTimePicker
                        value={toPickerDate(field.value)}
                        onChange={(date) =>
                          field.onChange(fromPickerDate(date))
                        }
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <div className='flex flex-wrap items-center gap-3'>
                <p className='text-muted-foreground min-w-0 flex-1 text-sm'>
                  {t(
                    'With no dates set, the theme follows the calendar: 1 December to 2 January every year.'
                  )}
                </p>
                <Button
                  type='button'
                  variant='outline'
                  size='sm'
                  onClick={() => {
                    form.setValue('startsAt', '', { shouldDirty: true })
                    form.setValue('endsAt', '', { shouldDirty: true })
                    form.clearErrors()
                  }}
                >
                  {t('Clear the dates')}
                </Button>
              </div>
            </>
          )}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
