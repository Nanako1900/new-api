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
import { useId } from 'react'

import sleepingCatBody from '@/assets/meow/sleeping-cat-body.webp'
import sleepingCatTail from '@/assets/meow/sleeping-cat-tail.webp'
import { useMeowSeason } from '@/hooks/use-meow-season'
import { cn } from '@/lib/utils'

// Decorative MeowAPI artwork. Every piece is aria-hidden: the cat touches are
// brand flavor only and never carry information on their own.

type ArtProps = {
  className?: string
}

/** Paw print, drawn in `currentColor`. */
export function PawPrint(props: ArtProps) {
  return (
    <svg
      viewBox='0 0 24 24'
      aria-hidden='true'
      className={cn('size-3.5 shrink-0', props.className)}
    >
      <ellipse cx='12' cy='16.5' rx='5.5' ry='4.5' fill='currentColor' />
      <circle cx='4.8' cy='10' r='2.4' fill='currentColor' />
      <circle cx='9.2' cy='5.2' r='2.4' fill='currentColor' />
      <circle cx='14.8' cy='5.2' r='2.4' fill='currentColor' />
      <circle cx='19.2' cy='10' r='2.4' fill='currentColor' />
    </svg>
  )
}

type CatEyesProps = ArtProps & {
  /**
   * Drawn on an ink surface in either theme (key card, gateway hub): the
   * eyes take their dark-mode colors.
   */
  onInk?: boolean
}

/**
 * The logo's eyes as a small badge: one black, one white with a black ring.
 */
export function CatEyes(props: CatEyesProps) {
  return (
    <span
      aria-hidden='true'
      className={cn('inline-flex shrink-0 gap-1', props.className)}
    >
      <span
        className={cn(
          'h-[11px] w-[9px] rounded-full',
          props.onInk ? 'bg-[#f3efe8]' : 'bg-meow-ink dark:bg-white'
        )}
      />
      <span
        className={cn(
          'h-[11px] w-[9px] rounded-full border-[2.5px]',
          props.onInk
            ? 'border-[#f3efe8]'
            : 'border-meow-ink bg-white dark:border-white dark:bg-transparent'
        )}
      />
    </span>
  )
}

/**
 * A Santa hat for the sleeping cat, drawn in the cat picture's own 450x283
 * space so it scales with it. The noise filters roughen the edges and add
 * strokes, to sit with the hand-drawn wool look of the cat. It pokes about 9%
 * of the picture's height above its top edge.
 */
function SantaHat() {
  const id = useId().replaceAll(':', '')
  const felt = `meow-hat-felt-${id}`
  const fluff = `meow-hat-fluff-${id}`

  return (
    <svg
      viewBox='0 0 450 283'
      className='absolute inset-0 size-full overflow-visible'
    >
      <defs>
        <filter id={felt} x='-20%' y='-20%' width='140%' height='140%'>
          <feTurbulence
            type='fractalNoise'
            baseFrequency='0.85'
            numOctaves='2'
            seed='4'
            result='noise'
          />
          <feDisplacementMap
            in='SourceGraphic'
            in2='noise'
            scale='2.2'
            result='soft'
          />
          <feTurbulence
            type='fractalNoise'
            baseFrequency='0.05 0.9'
            numOctaves='2'
            seed='9'
            result='fibre'
          />
          <feColorMatrix
            in='fibre'
            type='matrix'
            values='0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 0.55 -0.2'
            result='strokes'
          />
          <feComposite in='strokes' in2='soft' operator='in' result='shade' />
          <feMerge>
            <feMergeNode in='soft' />
            <feMergeNode in='shade' />
          </feMerge>
        </filter>
        <filter id={fluff} x='-30%' y='-30%' width='160%' height='160%'>
          <feTurbulence
            type='fractalNoise'
            baseFrequency='0.7'
            numOctaves='2'
            seed='2'
            result='noise'
          />
          <feDisplacementMap in='SourceGraphic' in2='noise' scale='4' />
        </filter>
      </defs>
      {/* The logo head's ear tips (27,13) and (93,13) land on this cat's. */}
      <g transform='translate(38 22) rotate(-7.1) scale(1.71) translate(-27 -13)'>
        {/* Turned so the strokes run diagonally, like the cat's wool. */}
        <g filter={`url(#${felt})`} transform='rotate(-62 60 20)'>
          <path
            transform='rotate(62 60 20)'
            d='M40 26C42 8 52-8 66-9C76-9.5 84-6 90 2C84-1 78-1 73 2C77 9 79.5 17 80 26Z'
            fill='#C8452F'
          />
        </g>
        <g filter={`url(#${fluff})`}>
          <g fill='#DCCDB2'>
            <rect
              x='36'
              y='21.2'
              width='48'
              height='12'
              rx='6'
              transform='rotate(-4 60 27.2)'
            />
            <circle cx='91' cy='4.7' r='6.5' />
          </g>
          <g fill='#FBF3E4'>
            <rect
              x='36'
              y='20'
              width='48'
              height='12'
              rx='6'
              transform='rotate(-4 60 26)'
            />
            <circle cx='91' cy='3.5' r='6.5' />
          </g>
        </g>
      </g>
    </svg>
  )
}

/**
 * The calico cat asleep on a ledge, its tail hanging over the front edge
 * and swaying (styles in meow.css). Two hand-drawn layers: the tail sits
 * behind the body so its root stays hidden while it swings.
 *
 * 150px wide by default (pass a width class to resize; the height follows).
 * The belly line is 34.4% of the height above the bottom, so to lay the cat
 * on an element use `absolute bottom-full translate-y-[34.4%]` inside it.
 *
 * During the Christmas season the cat wears a Santa hat.
 */
export function SleepingCat(props: ArtProps) {
  const season = useMeowSeason()

  return (
    <span
      aria-hidden='true'
      className={cn(
        'pointer-events-none relative block w-[150px] shrink-0 select-none',
        props.className
      )}
    >
      <img
        src={sleepingCatTail}
        alt=''
        draggable={false}
        className='meow-cat-tail absolute inset-0 size-full'
      />
      <img
        src={sleepingCatBody}
        alt=''
        width={450}
        height={283}
        draggable={false}
        className='relative block h-auto w-full'
      />
      {season === 'christmas' && <SantaHat />}
    </span>
  )
}
