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
import {
  MEOW_EVENTS,
  parseEventSchedule,
  type MeowEventSchedule,
} from '@/features/events/lib/events'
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

const eventScheduleSchema = z.object({
  plans: z.array(
    z
      .object({
        id: z.string(),
        enabled: z.boolean(),
        startsAt: z.string(),
        endsAt: z.string(),
      })
      .superRefine((plan, context) => {
        const issue = timeWindowIssue(plan.startsAt, plan.endsAt)
        if (issue) {
          context.addIssue({
            code: 'custom',
            path: [issue.field],
            message: issue.message,
          })
        }
      })
  ),
})

type EventScheduleFormValues = z.infer<typeof eventScheduleSchema>

/** One row per known event: the saved plan, or off with the suggested dates. */
function plansFrom(
  schedule: MeowEventSchedule
): EventScheduleFormValues['plans'] {
  return MEOW_EVENTS.map((event) => {
    const plan = schedule[event.id]
    const dated = plan && plan.startsAt !== '' && plan.endsAt !== ''
    return {
      id: event.id,
      enabled: plan?.enabled ?? false,
      startsAt: dated ? plan.startsAt : event.startsAt,
      endsAt: dated ? plan.endsAt : event.endsAt,
    }
  })
}

function toOption(plans: EventScheduleFormValues['plans']): string {
  const schedule: MeowEventSchedule = {}
  for (const plan of plans) {
    schedule[plan.id] = {
      enabled: plan.enabled,
      startsAt: plan.startsAt,
      endsAt: plan.endsAt,
    }
  }
  return JSON.stringify(schedule)
}

type EventScheduleSectionProps = {
  /** The saved `MeowEventSchedule` option; empty means no event is switched on. */
  defaultValue: string
}

/**
 * MeowAPI: switch each event on and set when it runs. An event that is off
 * shows nowhere: not in the sidebar, not on the events page.
 */
export function EventScheduleSection(props: EventScheduleSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const savedPlans = plansFrom(parseEventSchedule(props.defaultValue))
  const savedOption = toOption(savedPlans)
  const form = useForm<EventScheduleFormValues>({
    resolver: zodResolver(eventScheduleSchema),
    defaultValues: { plans: savedPlans },
  })
  const plans = useWatch({ control: form.control, name: 'plans' })

  useEffect(() => {
    form.reset({
      plans: plansFrom(JSON.parse(savedOption) as MeowEventSchedule),
    })
  }, [savedOption, form])

  const onSubmit = async (values: EventScheduleFormValues) => {
    const next = toOption(values.plans)
    // Nothing saved yet and nothing switched on: there is nothing to store.
    if (next === savedOption) return
    await updateOption.mutateAsync({ key: 'MeowEventSchedule', value: next })
  }

  return (
    <SettingsSection title={t('Event schedule')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />
          {MEOW_EVENTS.map((event, index) => (
            <fieldset
              key={event.id}
              className='grid min-w-0 gap-x-5 gap-y-4 rounded-xl border p-4 lg:grid-cols-2'
            >
              <legend className='px-1 text-sm font-semibold'>
                {t(event.title)}
              </legend>
              <FormField
                control={form.control}
                name={`plans.${index}.enabled`}
                render={({ field }) => (
                  <SettingsSwitchItem className='lg:col-span-2'>
                    <SettingsSwitchContent>
                      <FormLabel>{t('Show this event')}</FormLabel>
                      <FormDescription>
                        {t(
                          'While it is off, the event appears nowhere: not in the sidebar and not on the events page.'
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
              {plans[index]?.enabled && (
                <>
                  <FormField
                    control={form.control}
                    name={`plans.${index}.startsAt`}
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
                    name={`plans.${index}.endsAt`}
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
                </>
              )}
            </fieldset>
          ))}
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
