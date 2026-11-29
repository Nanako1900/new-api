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
import { QrCodeIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useTranslation } from 'react-i18next'

import { CommunitySupportDialog } from '@/components/community-support-dialog'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
} from '@/components/ui/card'
import { useCommunitySupportEnabled } from '@/hooks/use-community-support-enabled'

export function MeowCommunitySupportCard() {
  const { t } = useTranslation()
  const enabled = useCommunitySupportEnabled()
  if (!enabled) return null

  return (
    <Card className='gap-3 rounded-[22px] border ring-0'>
      <CardHeader className='px-5'>
        <h2 className='text-base font-extrabold'>{t('Community support')}</h2>
        <CardDescription className='text-[13px]'>
          {t(
            'Ask questions, report issues, or share suggestions in the group.'
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className='px-5'>
        <CommunitySupportDialog
          trigger={
            <Button variant='outline' size='sm'>
              <HugeiconsIcon
                icon={QrCodeIcon}
                data-icon='inline-start'
                aria-hidden='true'
              />
              {t('View group QR code')}
            </Button>
          }
        />
      </CardContent>
    </Card>
  )
}
