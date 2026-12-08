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

import { CampaignRewardGrantPanel } from './campaign-reward-grant-panel'
import { useUsers } from './users-provider'

export function UsersCampaignRewardDialog() {
  const { t } = useTranslation()
  const usersContext = useUsers()
  const isOpen = usersContext.open === 'campaign-reward'

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      usersContext.setOpen(null)
    }
  }

  return (
    <CampaignRewardGrantPanel
      defaultBenefitType='post_reply'
      active={isOpen}
      verificationActive={usersContext.verificationActive}
      requestVerification={usersContext.requestVerification}
      onGranted={() => usersContext.triggerRefresh()}
      renderWrapper={(content, confirmOpen) => (
        <Dialog
          open={isOpen && !confirmOpen && !usersContext.verificationActive}
          onOpenChange={handleOpenChange}
          title={t('Batch Activity Rewards')}
          description={t(
            'Issue Post Reply or Group Join bonuses in batch without changing existing inviter attribution. Lifetime deduplication across identities is enforced automatically.'
          )}
          contentClassName='sm:max-w-4xl'
          contentHeight='76vh'
        >
          {content}
        </Dialog>
      )}
    />
  )
}
