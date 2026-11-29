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
import { QrCodeIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useEffect, useState, type ChangeEvent } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { z } from 'zod'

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
import { Input } from '@/components/ui/input'

import { FormNavigationGuard } from '../components/form-navigation-guard'
import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'

const imageTypes = ['image/png', 'image/jpeg']
const maxImageBytes = 512 * 1024
const maxImageDimension = 2048
const invalidImageMessage =
  'Choose a valid PNG or JPG image up to 512 KB and 2048 × 2048 pixels.'
const qrImagePattern = /^data:image\/(?:png|jpeg);base64,/

const communitySupportSchema = z.object({
  qrCode: z
    .string()
    .refine((value) => value === '' || qrImagePattern.test(value), {
      message: invalidImageMessage,
    }),
})

type CommunitySupportValues = z.infer<typeof communitySupportSchema>

type CommunitySupportSectionProps = {
  defaultValue: string
}

export function CommunitySupportSection(props: CommunitySupportSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const [isReading, setIsReading] = useState(false)
  const form = useForm<CommunitySupportValues>({
    resolver: zodResolver(communitySupportSchema),
    defaultValues: { qrCode: props.defaultValue },
  })
  const qrCode = useWatch({ control: form.control, name: 'qrCode' })
  const { isDirty, isSubmitting, errors } = form.formState
  const isSaving = isSubmitting || updateOption.isPending
  const preview = qrImagePattern.test(qrCode) ? qrCode : ''

  useEffect(() => {
    form.reset({ qrCode: props.defaultValue })
  }, [form, props.defaultValue])

  function showImageError() {
    form.setError('qrCode', { type: 'validate', message: invalidImageMessage })
  }

  function chooseQRCode(event: ChangeEvent<HTMLInputElement>) {
    const file = event.currentTarget.files?.[0]
    event.currentTarget.value = ''
    if (!file) return
    if (!imageTypes.includes(file.type) || file.size > maxImageBytes) {
      showImageError()
      return
    }

    setIsReading(true)
    const reader = new FileReader()
    reader.onloadend = () => {
      setIsReading(false)
      if (typeof reader.result !== 'string') {
        showImageError()
        return
      }
      form.clearErrors('qrCode')
      form.setValue('qrCode', reader.result, { shouldDirty: true })
    }
    reader.readAsDataURL(file)
  }

  const onSubmit = form.handleSubmit(async (values) => {
    if (!isDirty || isReading || errors.qrCode) return
    try {
      await updateOption.mutateAsync({
        key: 'CommunitySupportQRCode',
        value: values.qrCode,
      })
      form.reset(values)
    } catch {
      // The shared mutation shows the server error; leave the draft editable.
    }
  })

  return (
    <SettingsSection title={t('Community support')}>
      <FormNavigationGuard when={isDirty} />
      <p className='text-muted-foreground text-sm'>
        {t(
          'Use the same group QR code in Overview, Usage Logs, and Getting started. Replace the image and save to update it, or remove it and save to hide the entries.'
        )}
      </p>
      <Form {...form}>
        <SettingsForm onSubmit={onSubmit}>
          <SettingsPageFormActions
            onSave={onSubmit}
            onReset={() => form.reset()}
            isSaving={isSaving}
            isSaveDisabled={!isDirty || isReading || !!errors.qrCode}
            isResetDisabled={(!isDirty && !errors.qrCode) || isReading}
          />
          <div className='grid gap-5 rounded-xl border p-4 sm:grid-cols-[minmax(0,1fr)_10rem] sm:items-center sm:p-5'>
            <FormField
              control={form.control}
              name='qrCode'
              render={({ field }) => (
                <FormItem className='min-w-0'>
                  <FormLabel>{t('Group invitation QR code')}</FormLabel>
                  <FormControl>
                    <Input
                      ref={field.ref}
                      type='file'
                      className='max-w-sm'
                      accept={imageTypes.join(',')}
                      disabled={isSaving || isReading}
                      onChange={chooseQRCode}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'PNG or JPG, up to 512 KB and 2048 × 2048 pixels. This image will be visible to anyone.'
                    )}
                  </FormDescription>
                  <FormMessage role='alert' />
                  {field.value !== '' && (
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      className='mt-1 w-fit'
                      disabled={isSaving || isReading}
                      onClick={() => {
                        form.clearErrors('qrCode')
                        field.onChange('')
                      }}
                    >
                      {t('Remove QR code')}
                    </Button>
                  )}
                </FormItem>
              )}
            />
            <div className='bg-muted/50 flex aspect-square w-40 max-w-full items-center justify-center rounded-xl border p-2 sm:justify-self-end'>
              {preview ? (
                <img
                  src={preview}
                  alt={t('QR code preview')}
                  className='size-full rounded-lg bg-white object-contain p-1.5'
                  onError={showImageError}
                  onLoad={(event) => {
                    const { naturalWidth, naturalHeight } = event.currentTarget
                    if (
                      Math.max(naturalWidth, naturalHeight) > maxImageDimension
                    ) {
                      showImageError()
                    }
                  }}
                />
              ) : (
                <div className='text-muted-foreground flex flex-col items-center gap-2 px-2 text-center text-xs'>
                  <HugeiconsIcon
                    icon={QrCodeIcon}
                    size={24}
                    aria-hidden='true'
                  />
                  {t('No QR code selected')}
                </div>
              )}
            </div>
          </div>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
