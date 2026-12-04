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
/**
 * MeowAPI snow: where a falling flake is, how hard the mouse's wake pushes
 * it, and how a pushed flake glides on. Pure maths, so the snow layer can
 * stay CSS-animated and only add an offset to the flakes a pointer stirred.
 */

export type Point = { x: number; y: number }

/** What the wake needs to know about one flake (see `meow-snow.tsx`). */
export type SnowFall = {
  /** Its column: share of the layer's width, 0 to 1. */
  xFraction: number
  /** Diameter in px. */
  size: number
  /** Sideways sway in px (negative sways the other way). */
  drift: number
}

/**
 * The fall path as [progress, share of the drift, height in vh]. Keep in step
 * with `@keyframes meow-snow-fall` in meow.css: both describe the same path.
 */
const FALL_PATH = [
  [0, 0, -4],
  [0.25, 1, 23],
  [0.5, 0.2, 51],
  [0.75, -0.7, 78],
  [1, 0.1, 106],
] as const

/** Flakes start this far above the layer's top edge (`top: -12px`). */
const START_TOP = -12

/** Centre of a flake, in px from the layer's top-left, `progress` (0 to 1) into its fall. */
export function flakePosition(
  flake: SnowFall,
  progress: number,
  view: { width: number; height: number }
): Point {
  const clamped = Math.min(1, Math.max(0, progress))
  let next = 1
  while (next < FALL_PATH.length - 1 && FALL_PATH[next][0] < clamped) next++
  const [fromAt, fromDrift, fromVh] = FALL_PATH[next - 1]
  const [toAt, toDrift, toVh] = FALL_PATH[next]
  const mix = (clamped - fromAt) / (toAt - fromAt)
  const driftShare = fromDrift + (toDrift - fromDrift) * mix
  const vh = fromVh + (toVh - fromVh) * mix
  return {
    x: flake.xFraction * view.width + flake.size / 2 + flake.drift * driftShare,
    y: START_TOP + flake.size / 2 + (vh / 100) * view.height,
  }
}

/** Flakes this close to the pointer (px) feel its wake. */
export const WAKE_RADIUS = 130
/** Pointer speed (px per ms) that gives the push strengths below… */
const FULL_SPEED = 0.8
/** …and how many times stronger a fast flick can get. */
const MAX_ENERGY = 2.5
/** Slower than this (px per ms) and the pointer stirs nothing. */
export const STILL_SPEED = 0.02
/** At that speed, right at the pointer, in px per ms²: pushed away from it… */
const PUSH = 0.0026
/** …dragged along with its movement… */
const DRAG = 0.0016
/** …and curled sideways, left or right by turns, for a bit of turbulence. */
const SWIRL = 0.0011

const NO_FORCE: Point = { x: 0, y: 0 }

/**
 * The push (an acceleration, px per ms²) on a flake at `position` from a
 * pointer moving at `velocity` (px per ms). A still pointer pushes nothing;
 * the push fades to zero at `WAKE_RADIUS`. `index` only decides which way
 * the flake curls.
 */
export function wakeForce(
  position: Point,
  pointer: Point,
  velocity: Point,
  index: number
): Point {
  const speed = Math.hypot(velocity.x, velocity.y)
  if (speed < STILL_SPEED) return NO_FORCE

  const dx = position.x - pointer.x
  const dy = position.y - pointer.y
  const distance = Math.hypot(dx, dy)
  if (distance >= WAKE_RADIUS) return NO_FORCE

  // A slow pointer barely stirs the air: below full speed the push falls off
  // with the square of the speed, above it grows in step up to the cap.
  const pace = speed / FULL_SPEED
  const energy = pace < 1 ? pace * pace : Math.min(MAX_ENERGY, pace)
  const strength = (1 - distance / WAKE_RADIUS) ** 2 * energy
  const alongX = velocity.x / speed
  const alongY = velocity.y / speed
  // Straight under the pointer there is no "away": go with the movement.
  const awayX = distance > 0.5 ? dx / distance : alongX
  const awayY = distance > 0.5 ? dy / distance : alongY
  const side = index % 2 === 0 ? 1 : -1

  return {
    x: (awayX * PUSH + alongX * DRAG - awayY * side * SWIRL) * strength,
    y: (awayY * PUSH + alongY * DRAG + awayX * side * SWIRL) * strength,
  }
}

/** How far the wake has carried a flake off its path, and how fast it is still going. */
export type Drift = { x: number; y: number; vx: number; vy: number }

/** A carried flake loses its speed over about this long (ms)… */
const GLIDE_MS = 620
/** …and below this speed (px per ms) it counts as stopped. */
const REST_SPEED = 0.004
/** Furthest a flake may be carried sideways, up and down (px). */
const MAX_SIDE = 240
const MAX_UP = 40
const MAX_DOWN = 170

/**
 * Advance a carried flake by `elapsed` ms under `force`: it speeds up
 * with the push, glides on and slows by itself, and stays where it ends up
 * (nothing pulls it back to its path). Returns true while it is still moving.
 */
export function carry(drift: Drift, force: Point, elapsed: number): boolean {
  const glide = Math.exp(-elapsed / GLIDE_MS)
  drift.vx = (drift.vx + force.x * elapsed) * glide
  drift.vy = (drift.vy + force.y * elapsed) * glide
  drift.x = Math.min(
    MAX_SIDE,
    Math.max(-MAX_SIDE, drift.x + drift.vx * elapsed)
  )
  drift.y = Math.min(MAX_DOWN, Math.max(-MAX_UP, drift.y + drift.vy * elapsed))
  if (Math.hypot(drift.vx, drift.vy) >= REST_SPEED) return true
  drift.vx = 0
  drift.vy = 0
  return false
}
