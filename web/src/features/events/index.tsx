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
import { CalendarDays, PartyPopper } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { EmptyState } from '@/components/empty-state'
import { MeowSectionLayout } from '@/components/meow-section-layout'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent } from '@/components/ui/card'
import { useMeowNow } from '@/lib/meow-clock'
import { cn } from '@/lib/utils'

import { CardPackArt } from './components/card-pack-art'
import { useMeowEvents } from './hooks/use-meow-events'
import {
  currentEvents,
  eventPeriod,
  eventStatus,
  pastEvents,
  type MeowEvent,
  type MeowEventStatus,
} from './lib/events'

const STATUS_LABEL: Record<MeowEventStatus, string> = {
  live: 'Live now',
  upcoming: 'Coming soon',
  ended: 'Ended',
}

function EventCard(props: { event: MeowEvent; status: MeowEventStatus }) {
  const { t } = useTranslation()
  const ended = props.status === 'ended'

  return (
    <Card className={cn(ended && 'opacity-75')}>
      <CardContent className='flex flex-col gap-5 sm:flex-row sm:items-center sm:gap-7'>
        <CardPackArt className={cn('mx-auto sm:mx-0', ended && 'grayscale')} />
        <div className='flex min-w-0 flex-1 flex-col gap-2.5'>
          <Badge
            variant={props.status === 'live' ? 'default' : 'outline'}
            className={cn(props.status === 'live' && 'font-semibold')}
          >
            {t(STATUS_LABEL[props.status])}
          </Badge>
          <h3 className='text-xl font-extrabold tracking-[-0.02em] sm:text-2xl'>
            {t(props.event.title)}
          </h3>
          <p className='text-muted-foreground max-w-prose text-sm leading-relaxed'>
            {t(props.event.summary)}
          </p>
          <p className='text-muted-foreground flex items-center gap-1.5 text-sm tabular-nums'>
            <CalendarDays aria-hidden='true' className='size-4 shrink-0' />
            {eventPeriod(props.event)}
          </p>
          {props.status === 'upcoming' && (
            <p className='text-meow-accent-text text-sm font-semibold'>
              {t('The rules will be announced before it starts.')}
            </p>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

/** MeowAPI: the events page — what is on now, what is coming, what has been. */
export function Events() {
  const { t } = useTranslation()
  const now = useMeowNow()
  const events = useMeowEvents()
  const current = currentEvents(events, now)
  const past = pastEvents(events, now)

  return (
    <MeowSectionLayout>
      <MeowSectionLayout.Title>{t('Events')}</MeowSectionLayout.Title>
      <MeowSectionLayout.Content>
        <div className='flex flex-col gap-8'>
          <section className='flex flex-col gap-3'>
            <h2 className='text-base font-bold'>{t('Current events')}</h2>
            {current.length === 0 ? (
              <EmptyState
                bordered
                icon={PartyPopper}
                className='min-h-[220px]'
                title={t('Nothing is running right now')}
                description={t('New events will show up here.')}
              />
            ) : (
              current.map((event) => (
                <EventCard
                  key={event.id}
                  event={event}
                  status={eventStatus(event, now)}
                />
              ))
            )}
          </section>

          <section className='flex flex-col gap-3'>
            <h2 className='text-base font-bold'>{t('Past events')}</h2>
            {past.length === 0 ? (
              <p className='text-muted-foreground text-sm'>
                {t('No past events yet.')}
              </p>
            ) : (
              past.map((event) => (
                <EventCard key={event.id} event={event} status='ended' />
              ))
            )}
          </section>
        </div>
      </MeowSectionLayout.Content>
    </MeowSectionLayout>
  )
}
