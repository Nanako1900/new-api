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
import { Snowflake } from 'lucide-react'
import { useReducedMotion } from 'motion/react'
import { useEffect, useRef, type CSSProperties, type RefObject } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useMeowSeason } from '@/hooks/use-meow-season'
import {
  carry,
  flakePosition,
  STILL_SPEED,
  wakeForce,
  type Drift,
  type SnowFall,
} from '@/lib/meow-snow-wake'
import { cn } from '@/lib/utils'
import { useMeowSnowStore } from '@/stores/meow-snow-store'

const FLAKE_COUNT = 30

/** Small seeded generator, so the flakes sit in the same places on every render. */
function seededRandom(seed: number): () => number {
  let state = seed
  return () => {
    state = (state + 0x6d2b79f5) | 0
    let mixed = Math.imul(state ^ (state >>> 15), 1 | state)
    mixed = (mixed + Math.imul(mixed ^ (mixed >>> 7), 61 | mixed)) ^ mixed
    return ((mixed ^ (mixed >>> 14)) >>> 0) / 4294967296
  }
}

type Flake = {
  id: string
  /** Phones get half the flakes. */
  desktopOnly: boolean
  /** Drawn as a six-armed crystal instead of a round flake. */
  crystal: boolean
  /** The same column, size and sway as in `style`, as numbers for the wake. */
  fall: SnowFall
  style: CSSProperties
}

function buildFlakes(count: number): Flake[] {
  const random = seededRandom(20261225)
  return Array.from({ length: count }, (_, index) => {
    const duration = 11 + random() * 12
    const crystal = index % 3 === 0
    const fall: SnowFall = {
      // Spread evenly across the width, with a little jitter per flake.
      xFraction: (index + random()) / count,
      size: crystal ? 11 + random() * 7 : 4 + random() * 4,
      drift: (random() - 0.5) * 90,
    }
    return {
      id: `flake-${index}`,
      desktopOnly: index % 2 === 1,
      crystal,
      fall,
      style: {
        '--x': `${fall.xFraction * 100}%`,
        '--size': `${fall.size}px`,
        '--o': `${0.7 + random() * 0.3}`,
        '--drift': `${fall.drift}px`,
        // Only crystals turn as they fall, either way round.
        '--spin': crystal
          ? `${(random() < 0.5 ? -1 : 1) * (140 + random() * 220)}deg`
          : '0deg',
        '--dur': `${duration}s`,
        // A negative delay starts each flake part-way down its fall.
        '--delay': `${-random() * duration}s`,
      } as CSSProperties,
    }
  })
}

const FLAKES = buildFlakes(FLAKE_COUNT)

/** After the mouse stops, its wake dies down over about this long (ms). */
const WAKE_FADE_MS = 220

/**
 * Lets a moving mouse stir the flakes near it. The fall itself stays a CSS
 * animation; a stirred flake gets a `translate` on top of it: the wake pushes
 * it, it glides on and slows, and then keeps falling from where it ended up.
 * It goes back to its own column when its fall starts over, out of sight
 * above the page. Nothing runs between mouse movements: a frame loop starts
 * on a move and stops once the wake has died down and every flake has
 * stopped gliding.
 */
function useSnowWake(layer: RefObject<HTMLDivElement | null>) {
  useEffect(() => {
    const root = layer.current
    if (!root) return

    const elements = [...root.children] as Array<HTMLElement | SVGElement>
    const drifts: Drift[] = FLAKES.map(() => ({ x: 0, y: 0, vx: 0, vy: 0 }))
    const falls: Array<Animation | undefined> = []
    const pointer = { x: 0, y: 0 }
    const velocity = { x: 0, y: 0 }
    const view = { width: root.clientWidth, height: root.clientHeight }
    let lastMove = 0
    let lastFrame = 0
    let frame = 0

    // How far through its fall a flake is, read from its CSS animation.
    const progressOf = (index: number): number | null => {
      let fall = falls[index]
      if (fall?.playState !== 'running') {
        fall = elements[index].getAnimations?.().at(0)
        falls[index] = fall
      }
      return fall?.effect?.getComputedTiming().progress ?? null
    }

    const step = (now: number) => {
      const elapsed = Math.min(now - lastFrame, 50)
      lastFrame = now
      const fade = Math.exp(-elapsed / WAKE_FADE_MS)
      velocity.x *= fade
      velocity.y *= fade
      const stirring = Math.hypot(velocity.x, velocity.y) >= STILL_SPEED
      let moving = stirring

      for (const [index, flake] of FLAKES.entries()) {
        const drift = drifts[index]
        const progress = stirring ? progressOf(index) : null
        let force = { x: 0, y: 0 }
        if (progress !== null) {
          const position = flakePosition(flake.fall, progress, view)
          position.x += drift.x
          position.y += drift.y
          force = wakeForce(position, pointer, velocity, index)
        }
        const pushed = force.x !== 0 || force.y !== 0
        if (!pushed && drift.vx === 0 && drift.vy === 0) continue

        if (carry(drift, force, elapsed)) moving = true
        elements[index].style.translate =
          `${drift.x.toFixed(1)}px ${drift.y.toFixed(1)}px`
      }

      frame = moving ? requestAnimationFrame(step) : 0
    }

    // A fall starting over happens above the page: back to its own column.
    const onFallRestart = (event: AnimationEvent) => {
      const index = elements.indexOf(event.target as HTMLElement | SVGElement)
      if (index === -1) return
      Object.assign(drifts[index], { x: 0, y: 0, vx: 0, vy: 0 })
      elements[index].style.translate = ''
    }

    const onMove = (event: PointerEvent) => {
      if (event.pointerType !== 'mouse') return
      const sinceLast = event.timeStamp - lastMove
      if (sinceLast > 0 && sinceLast < 120) {
        // Blend each sample in, so one jittery event does not spike the speed.
        const blend = 0.4
        velocity.x +=
          ((event.clientX - pointer.x) / sinceLast - velocity.x) * blend
        velocity.y +=
          ((event.clientY - pointer.y) / sinceLast - velocity.y) * blend
      }
      pointer.x = event.clientX
      pointer.y = event.clientY
      lastMove = event.timeStamp
      if (frame === 0) {
        lastFrame = performance.now()
        frame = requestAnimationFrame(step)
      }
    }
    const onResize = () => {
      view.width = root.clientWidth
      view.height = root.clientHeight
    }

    window.addEventListener('pointermove', onMove, { passive: true })
    window.addEventListener('resize', onResize, { passive: true })
    root.addEventListener('animationiteration', onFallRestart)
    return () => {
      root.removeEventListener('animationiteration', onFallRestart)
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('resize', onResize)
      cancelAnimationFrame(frame)
    }
  }, [layer])
}

function SnowLayer() {
  const layer = useRef<HTMLDivElement>(null)
  useSnowWake(layer)

  return (
    <div ref={layer} aria-hidden='true' className='meow-snow'>
      {FLAKES.map((flake) => {
        const Shape = flake.crystal ? Snowflake : 'span'
        return (
          <Shape
            key={flake.id}
            className={cn(
              'meow-snowflake',
              flake.crystal && 'meow-snowflake-crystal',
              flake.desktopOnly && 'max-sm:hidden'
            )}
            style={flake.style}
          />
        )
      })}
    </div>
  )
}

/**
 * MeowAPI: light snow over every page during the Christmas season. Purely
 * decorative: it never takes clicks, it is skipped for visitors who prefer
 * reduced motion, and `MeowSnowToggle` turns it off. A moving mouse stirs
 * the flakes it passes.
 */
export function MeowSnow() {
  const season = useMeowSeason()
  const enabled = useMeowSnowStore((state) => state.enabled)
  const shouldReduce = useReducedMotion()

  if (season !== 'christmas' || !enabled || shouldReduce) return null

  return <SnowLayer />
}

/** Header button that turns the seasonal snow off and on again. */
export function MeowSnowToggle() {
  const { t } = useTranslation()
  const season = useMeowSeason()
  const enabled = useMeowSnowStore((state) => state.enabled)
  const toggle = useMeowSnowStore((state) => state.toggle)
  const shouldReduce = useReducedMotion()

  if (season !== 'christmas' || shouldReduce) return null

  const label = enabled ? t('Turn snow off') : t('Turn snow on')
  return (
    <Button
      type='button'
      variant='ghost'
      size='icon'
      className='h-9 w-9'
      aria-pressed={enabled}
      title={label}
      onClick={toggle}
    >
      <Snowflake
        aria-hidden='true'
        className={cn('size-[1.2rem]', !enabled && 'opacity-40')}
      />
      <span className='sr-only'>{label}</span>
    </Button>
  )
}
