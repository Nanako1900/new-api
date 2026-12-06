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
import type { Table } from '@tanstack/react-table'
import { Ban } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTableBulkActions as BulkActionsToolbar } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'
import { useAuthStore } from '@/stores/auth-store'

import { batchDisableUsers } from '../api'
import { ERROR_MESSAGES, USER_STATUS, isUserDeleted } from '../constants'
import type { User } from '../types'
import { useUsers } from './users-provider'

const MAX_BATCH_DISABLE_USERS = 200
const MAX_BAN_REMARK_LENGTH = 255

interface DataTableBulkActionsProps {
  table: Table<User>
}

export function DataTableBulkActions(props: DataTableBulkActionsProps) {
  const { t } = useTranslation()
  const usersContext = useUsers()
  const currentUser = useAuthStore((state) => state.auth.user)
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [banRemark, setBanRemark] = useState('')
  const [isDisabling, setIsDisabling] = useState(false)

  const selectedRows = props.table.getFilteredSelectedRowModel().rows

  const selectionSummary = useMemo(() => {
    const disableableUsers: User[] = []
    let skippedCount = 0
    let linuxDoCount = 0

    for (const row of selectedRows) {
      const target = row.original
      const canManage =
        currentUser != null &&
        target.id !== currentUser.id &&
        target.role < currentUser.role
      const isActionable =
        canManage &&
        !isUserDeleted(target) &&
        target.status === USER_STATUS.ENABLED

      if (!isActionable) {
        skippedCount++
        continue
      }

      if (disableableUsers.length < MAX_BATCH_DISABLE_USERS) {
        disableableUsers.push(target)
        if (target.linux_do_id?.trim()) {
          linuxDoCount++
        }
      } else {
        skippedCount++
      }
    }

    const ids = [...new Set(disableableUsers.map((user) => user.id))].sort(
      (a, b) => a - b
    )

    return {
      ids,
      skippedCount,
      linuxDoCount,
    }
  }, [selectedRows, currentUser])

  const handleConfirmOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && !isDisabling) {
      setConfirmOpen(false)
      setBanRemark('')
      return
    }
    setConfirmOpen(nextOpen)
  }

  const handleConfirmBatchDisable = async () => {
    if (selectionSummary.ids.length === 0) return

    const trimmedRemark = banRemark.trim()
    const context = trimmedRemark
      ? { user_ids: selectionSummary.ids, remark: trimmedRemark }
      : { user_ids: selectionSummary.ids }

    setIsDisabling(true)
    try {
      const proof = await usersContext.requestVerification({
        scope: 'admin.user.batch_disable',
        context,
        title: t('Verify to batch disable users'),
        description: t(
          'Confirm your identity before disabling {{count}} selected accounts.',
          { count: selectionSummary.ids.length }
        ),
      })
      if (!proof) return

      const response = await batchDisableUsers(
        { user_ids: selectionSummary.ids, remark: trimmedRemark },
        proof.proof_token
      )
      if (!response.success || !response.data) {
        handleServerError(response, t('Failed to batch disable users'))
        return
      }

      const result = response.data
      toast.success(
        t(
          'Disabled {{disabled}} accounts ({{already}} already disabled, {{skipped}} skipped).',
          {
            disabled: result.disabled_count,
            already: result.already_disabled_count,
            skipped: result.skipped_count,
          }
        )
      )
      setConfirmOpen(false)
      setBanRemark('')
      props.table.resetRowSelection()
      usersContext.triggerRefresh()
    } catch (error) {
      handleServerError(
        AuthOperationError.from(error),
        t(ERROR_MESSAGES.UNEXPECTED)
      )
    } finally {
      setIsDisabling(false)
    }
  }

  return (
    <>
      <BulkActionsToolbar table={props.table} entityName='user'>
        <Button
          type='button'
          variant='destructive'
          size='sm'
          disabled={selectionSummary.ids.length === 0 || isDisabling}
          onClick={() => setConfirmOpen(true)}
        >
          <Ban className='size-4' />
          {t('Disable Selected ({{count}})', {
            count: selectionSummary.ids.length,
          })}
        </Button>
      </BulkActionsToolbar>

      <ConfirmDialog
        open={confirmOpen && !usersContext.verificationActive}
        onOpenChange={handleConfirmOpenChange}
        title={t('Batch disable {{count}} accounts?', {
          count: selectionSummary.ids.length,
        })}
        desc={
          <div className='space-y-2'>
            <p>
              {t(
                'Selected accounts will be disabled immediately, active sessions revoked, and API keys invalidated.'
              )}
            </p>
            {selectionSummary.skippedCount > 0 && (
              <p className='text-muted-foreground text-xs'>
                {t(
                  '{{skipped}} selected accounts will be skipped (deleted, already disabled, or protected).',
                  { skipped: selectionSummary.skippedCount }
                )}
              </p>
            )}
            {selectionSummary.linuxDoCount > 0 && (
              <p className='border-destructive/40 bg-destructive/10 text-destructive rounded-md border px-2.5 py-1.5 text-xs font-medium'>
                {t(
                  'Warning: selection includes {{count}} LinuxDO-linked accounts. Double-check before confirming.',
                  { count: selectionSummary.linuxDoCount }
                )}
              </p>
            )}
          </div>
        }
        confirmText={
          isDisabling
            ? t('Disabling...')
            : t('Disable {{count}} Accounts', {
                count: selectionSummary.ids.length,
              })
        }
        destructive
        disabled={selectionSummary.ids.length === 0}
        isLoading={isDisabling}
        handleConfirm={handleConfirmBatchDisable}
      >
        <div className='space-y-1.5'>
          <div className='flex items-center justify-between'>
            <Label htmlFor='users-bulk-ban-remark' className='text-xs'>
              {t('Ban reason (saved to user remark)')}
            </Label>
            <span className='text-muted-foreground text-xs tabular-nums'>
              {banRemark.length}/{MAX_BAN_REMARK_LENGTH}
            </span>
          </div>
          <Input
            id='users-bulk-ban-remark'
            value={banRemark}
            maxLength={MAX_BAN_REMARK_LENGTH}
            onChange={(event) => setBanRemark(event.target.value)}
            placeholder={t(
              'Optional reason appended to each disabled user remark'
            )}
          />
        </div>
      </ConfirmDialog>
    </>
  )
}
