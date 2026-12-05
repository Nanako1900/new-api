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
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'

import type { BindInviterResult } from '../types'
import { BindInviterSection } from './bind-inviter-section'

interface BindInviterDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  inviterId?: number
  canBind?: boolean
  remainingSeconds?: number
  onBound?: (result: BindInviterResult) => void | Promise<void>
}

export function BindInviterDialog(props: BindInviterDialogProps) {
  const { t } = useTranslation()

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Bind invitation code')}
      description={t(
        'Forgot to use a referral link during sign-up? Enter an invitation code within 24 hours of registration.'
      )}
      contentClassName='sm:max-w-md'
    >
      <BindInviterSection
        inviterId={props.inviterId}
        canBind={props.canBind}
        remainingSeconds={props.remainingSeconds}
        showBoundStatus={false}
        className='border-0 bg-transparent p-0'
        onBound={async (result) => {
          await props.onBound?.(result)
          props.onOpenChange(false)
        }}
      />
    </Dialog>
  )
}
