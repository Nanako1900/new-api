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
import { expect, test } from 'vitest'

import {
  carry,
  flakePosition,
  WAKE_RADIUS,
  wakeForce,
  type Drift,
} from '../meow-snow-wake'

const view = { width: 1000, height: 800 }
const flake = { xFraction: 0.5, size: 10, drift: 40 }

test('a flake starts just above the layer in its own column', () => {
  // top -12px, centre 5px lower, raised 4vh (32px); column at 500px plus half its size
  expect(flakePosition(flake, 0, view)).toEqual({ x: 505, y: -39 })
})

test('a flake follows the sway of the fall path and ends below the layer', () => {
  expect(flakePosition(flake, 0.25, view)).toEqual({ x: 545, y: 177 })
  expect(flakePosition(flake, 0.5, view).x).toBeCloseTo(513)
  expect(flakePosition(flake, 0.75, view).x).toBeCloseTo(477)
  expect(flakePosition(flake, 1, view).y).toBeCloseTo(841)
})

test('between two points of the path a flake is part-way between them', () => {
  // Half-way from the start (drift 0, -4vh) to the first sway (drift 1, 23vh).
  expect(flakePosition(flake, 0.125, view)).toEqual({ x: 525, y: 69 })
})

const pointer = { x: 500, y: 400 }
const sweepRight = { x: 1, y: 0 }

test('a pointer that is not moving pushes nothing', () => {
  expect(wakeForce({ x: 510, y: 400 }, pointer, { x: 0, y: 0 }, 0)).toEqual({
    x: 0,
    y: 0,
  })
})

test('flakes at or beyond the wake radius are left alone', () => {
  const edge = { x: pointer.x + WAKE_RADIUS, y: pointer.y }

  expect(wakeForce(edge, pointer, sweepRight, 0)).toEqual({ x: 0, y: 0 })
})

test('a flake above a pointer sweeping right is pushed up and dragged right', () => {
  const push = wakeForce({ x: 500, y: 360 }, pointer, sweepRight, 0)

  expect(push.y).toBeLessThan(0)
  expect(push.x).toBeGreaterThan(0)
})

test('neighbouring flakes curl opposite ways', () => {
  const above = { x: 500, y: 360 }
  const even = wakeForce(above, pointer, { x: 0, y: 1 }, 0)
  const odd = wakeForce(above, pointer, { x: 0, y: 1 }, 1)

  // The pointer moves straight down, so any sideways push is the curl.
  expect(Math.sign(even.x)).toBe(-Math.sign(odd.x))
  expect(even.x).not.toBe(0)
})

test('the push grows with pointer speed up to a cap, and with closeness', () => {
  const near = { x: 520, y: 400 }
  const far = { x: 600, y: 400 }
  const size = (p: { x: number; y: number }) => Math.hypot(p.x, p.y)
  const at = (speed: number) =>
    size(wakeForce(near, pointer, { x: speed, y: 0 }, 0))

  expect(at(0.2)).toBeGreaterThan(0)
  expect(at(0.8)).toBeGreaterThan(at(0.2))
  expect(at(1.6)).toBeGreaterThan(at(0.8))
  // A flick faster than the cap pushes no harder.
  expect(at(8)).toBeCloseTo(at(4))
  expect(size(wakeForce(far, pointer, sweepRight, 0))).toBeLessThan(at(1))
})

test('a slow pointer stirs far less than its speed alone would suggest', () => {
  const near = { x: 520, y: 400 }
  const size = (speed: number) => {
    const force = wakeForce(near, pointer, { x: speed, y: 0 }, 0)
    return Math.hypot(force.x, force.y)
  }

  // A quarter of the speed gives well under a quarter of the push.
  expect(size(0.2)).toBeLessThan(size(0.8) / 8)
})

const still = (): Drift => ({ x: 0, y: 0, vx: 0, vy: 0 })

test('a pushed flake keeps gliding after the push ends, then stays where it stopped', () => {
  const drift = still()

  // Pushed to the right for 150ms, then left alone.
  for (let ms = 0; ms < 150; ms += 16) carry(drift, { x: 0.0019, y: 0 }, 16)
  const whenPushEnded = drift.x
  let frames = 0
  while (carry(drift, { x: 0, y: 0 }, 16)) frames++

  expect(whenPushEnded).toBeGreaterThan(5)
  // It coasts well past where the push left it, for a second or more…
  expect(drift.x).toBeGreaterThan(whenPushEnded * 2)
  expect(frames * 16).toBeGreaterThan(1000)
  // …and once stopped it is not pulled back to its path.
  const rest = drift.x
  expect(carry(drift, { x: 0, y: 0 }, 1000)).toBe(false)
  expect(drift.x).toBe(rest)
  expect(drift).toMatchObject({ vx: 0, vy: 0 })
})

test('a flake nobody pushed does not move', () => {
  const drift = still()

  expect(carry(drift, { x: 0, y: 0 }, 16)).toBe(false)
  expect(drift).toEqual(still())
})

test('a flake is never carried off further than its limits', () => {
  const right = still()
  const up = still()
  for (let i = 0; i < 400; i++) {
    carry(right, { x: 0.01, y: 0 }, 16)
    carry(up, { x: 0, y: -0.01 }, 16)
  }

  expect(right.x).toBe(240)
  expect(up.y).toBe(-40)
})
