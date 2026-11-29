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
import { Download01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useId, useState, type ReactElement } from 'react'
import { useTranslation } from 'react-i18next'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'

const communityQRCodeURL = '/api/community/qr-code'

export function CommunitySupportDialog({
  trigger,
  onOpenChange,
}: {
  trigger: ReactElement
  onOpenChange?: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const requestScope = useId()
  const [openCount, setOpenCount] = useState(0)
  const [imageFailed, setImageFailed] = useState(false)

  // Browsers may reuse an already decoded image in the same page, even with no-store.
  const imageURL = `${communityQRCodeURL}?view=${encodeURIComponent(requestScope)}-${openCount}`

  return (
    <Dialog
      title={t('Community support')}
      description={t(
        'Ask questions, report issues, or share suggestions in the group.'
      )}
      contentClassName='sm:max-w-sm'
      onOpenChange={(open) => {
        if (open) {
          setOpenCount((count) => count + 1)
          setImageFailed(false)
        }
        onOpenChange?.(open)
      }}
      trigger={trigger}
    >
      {imageFailed ? (
        <p
          role='status'
          className='text-muted-foreground py-8 text-center text-sm'
        >
          {t('The QR code could not be loaded. Try again later.')}
        </p>
      ) : (
        <div className='flex flex-col items-center gap-4 text-center'>
          <div className='bg-muted/50 max-w-full rounded-2xl border p-3'>
            <img
              src={imageURL}
              alt={t('Group invitation QR code')}
              className='aspect-square w-56 max-w-full rounded-xl bg-white object-contain p-2'
              onError={() => setImageFailed(true)}
            />
          </div>
          <p className='text-muted-foreground text-sm'>
            {t(
              'Scan to join the group. On your phone, save the QR code and scan it from your photo album.'
            )}
          </p>
          <Button
            variant='outline'
            size='sm'
            nativeButton={false}
            render={<a href={imageURL} download />}
          >
            <HugeiconsIcon
              icon={Download01Icon}
              data-icon='inline-start'
              aria-hidden='true'
            />
            {t('Save QR code')}
          </Button>
        </div>
      )}
    </Dialog>
  )
}
