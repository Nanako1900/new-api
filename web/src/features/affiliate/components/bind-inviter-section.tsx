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
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Clock, Ticket, UserCheck } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  clearAffiliateCode,
  getAffiliateCode,
} from '@/features/auth/lib/storage'
import { toIntlLocale } from '@/i18n/languages'
import { getSelf } from '@/lib/api'
import { formatQuota } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { cn } from '@/lib/utils'
import { type AuthUser, useAuthStore } from '@/stores/auth-store'

import { bindInviter } from '../api'
import { useBindInviterCountdown } from '../hooks/use-bind-inviter-countdown'
import {
  bindInviterSchema,
  formatBindRemainingTime,
  parseAffiliateCodeInput,
  type BindInviterValues,
} from '../lib/form'
import type { BindInviterResult } from '../types'

interface BindInviterSectionProps {
  inviterId?: number
  inviterName?: string
  canBind?: boolean
  remainingSeconds?: number
  onBound?: (result: BindInviterResult) => void | Promise<void>
  className?: string
  showBoundStatus?: boolean
}

function getInitialAffiliateCode(ownAffCode?: string): string {
  const stored = parseAffiliateCodeInput(getAffiliateCode())
  if (!stored || stored === ownAffCode) return ''
  return stored
}

export function BindInviterSection(props: BindInviterSectionProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const queryClient = useQueryClient()
  const ownAffCode = useAuthStore((state) => state.auth.user?.aff_code)
  const [pendingCode, setPendingCode] = useState<string | null>(null)

  const remaining = useBindInviterCountdown(
    props.canBind === true,
    props.remainingSeconds
  )

  const form = useForm<BindInviterValues>({
    resolver: zodResolver(bindInviterSchema),
    defaultValues: {
      aff_code: getInitialAffiliateCode(ownAffCode),
    },
  })

  const mutation = useMutation({
    mutationFn: (code: string) => bindInviter(code),
    onSuccess: async (result) => {
      setPendingCode(null)
      form.reset({ aff_code: '' })
      clearAffiliateCode()

      try {
        const selfRes = await getSelf()
        if (selfRes.success && selfRes.data) {
          useAuthStore.getState().auth.setUser(selfRes.data as AuthUser)
        }
      } catch {
        // Ignore refresh error; query invalidation below still updates affiliate data.
      }

      await queryClient.invalidateQueries({ queryKey: ['affiliate'] })
      await queryClient.invalidateQueries({ queryKey: ['user-bonuses'] })
      await props.onBound?.(result)

      if (result.invitee_bonus_quota > 0) {
        toast.success(
          t('Invitation code bound. Received {{quota}} bonus.', {
            quota: formatQuota(result.invitee_bonus_quota),
          })
        )
      } else {
        toast.success(t('Invitation code bound successfully'))
      }
    },
    onError: (error) => {
      setPendingCode(null)
      handleServerError(error)
    },
  })

  if (props.inviterId && props.inviterId > 0) {
    if (props.showBoundStatus === false) return null
    const inviterLabel = props.inviterName || `#${props.inviterId}`
    return (
      <div
        className={cn(
          'text-muted-foreground flex items-center gap-2 text-xs',
          props.className
        )}
      >
        <UserCheck className='size-3.5 shrink-0' aria-hidden='true' />
        <span>{t('Invited by: {{inviter}}', { inviter: inviterLabel })}</span>
      </div>
    )
  }

  if (!props.canBind || remaining <= 0) {
    return null
  }

  const remainingLabel = formatBindRemainingTime(remaining, t, locale)

  return (
    <div
      className={cn(
        'border-border bg-muted/30 space-y-2.5 rounded-lg border p-3.5',
        props.className
      )}
    >
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='flex items-center gap-2 text-sm font-medium'>
          <Ticket className='text-primary size-4 shrink-0' aria-hidden='true' />
          <span>{t('Have an invitation code?')}</span>
        </div>
        {remainingLabel && (
          <Badge variant='secondary' className='gap-1 font-normal tabular-nums'>
            <Clock className='size-3' aria-hidden='true' />
            {remainingLabel}
          </Badge>
        )}
      </div>

      <Form {...form}>
        <form
          onSubmit={form.handleSubmit((values) =>
            setPendingCode(values.aff_code)
          )}
          className='space-y-2'
        >
          <FormField
            control={form.control}
            name='aff_code'
            render={({ field }) => (
              <FormItem className='space-y-1.5'>
                <FormLabel className='sr-only'>
                  {t('Invitation code')}
                </FormLabel>
                <div className='flex flex-col gap-2 sm:flex-row'>
                  <FormControl>
                    <Input
                      {...field}
                      placeholder={t('Enter invitation code or referral link')}
                      autoComplete='off'
                      disabled={mutation.isPending}
                      className='bg-background flex-1'
                    />
                  </FormControl>
                  <Button
                    type='submit'
                    size='sm'
                    className='h-9 shrink-0 px-4'
                    disabled={mutation.isPending || remaining <= 0}
                  >
                    {t('Bind')}
                  </Button>
                </div>
                <FormMessage />
              </FormItem>
            )}
          />
          <p className='text-muted-foreground text-xs'>
            {t(
              'Can be bound once within 24 hours of registration. Cashback applies to new recharge orders only.'
            )}
          </p>
        </form>
      </Form>

      <ConfirmDialog
        open={pendingCode !== null}
        onOpenChange={(open) => {
          if (!open && !mutation.isPending) setPendingCode(null)
        }}
        title={t('Confirm invitation code')}
        desc={t(
          'Bind invitation code {{code}}? Once bound, it cannot be changed, and cashback applies to new recharge orders only.',
          { code: pendingCode ?? '' }
        )}
        confirmText={t('Bind')}
        isLoading={mutation.isPending}
        disabled={remaining <= 0}
        handleConfirm={() => {
          if (!pendingCode) return
          mutation.mutate(pendingCode)
        }}
      />
    </div>
  )
}
