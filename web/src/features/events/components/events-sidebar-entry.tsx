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
import { Link, useLocation } from '@tanstack/react-router'
import { Gift } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import {
  SidebarGroup,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from '@/components/ui/sidebar'
import { useMeowNow } from '@/lib/meow-clock'
import { cn } from '@/lib/utils'
import { useAuthStore } from '@/stores/auth-store'

import { useMeowEvents } from '../hooks/use-meow-events'
import { currentEvents, eventStatus } from '../lib/events'

/**
 * MeowAPI: "Events" at the top of the console sidebar. While an event is
 * running the entry shimmers and carries a "Live now" pill, so nobody misses
 * it; an announced event shows a quiet "Coming soon" badge instead.
 */
export function EventsSidebarEntry() {
  const { t } = useTranslation()
  const sidebar = useSidebar()
  const pathname = useLocation({ select: (location) => location.pathname })
  const signedIn = useAuthStore((state) => state.auth.user?.id !== undefined)
  const now = useMeowNow()
  const events = useMeowEvents()

  if (!signedIn) return null

  const next = currentEvents(events, now).at(0)
  const live = next !== undefined && eventStatus(next, now) === 'live'
  const upcoming = next !== undefined && !live
  const active = pathname === '/events' || pathname.startsWith('/events/')

  return (
    <SidebarGroup className='px-2 pt-1 pb-0'>
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton
            isActive={active}
            tooltip={live ? `${t('Events')} · ${t('Live now')}` : t('Events')}
            data-event-live={live || undefined}
            className={cn(live && 'meow-event-live')}
            render={
              <Link
                to='/events'
                preload={sidebar.isMobile ? false : undefined}
                onClick={() => sidebar.setOpenMobile(false)}
              />
            }
          >
            <Gift
              aria-hidden='true'
              className={cn('shrink-0', live && 'meow-event-icon')}
            />
            <span
              className={cn(
                'min-w-0 flex-1 truncate',
                live && 'meow-event-label'
              )}
            >
              {t('Events')}
            </span>
            {live && !active && (
              <span className='meow-event-pill'>{t('Live now')}</span>
            )}
            {upcoming && !active && (
              <Badge variant='outline' className='shrink-0 font-normal'>
                {t('Coming soon')}
              </Badge>
            )}
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarGroup>
  )
}
