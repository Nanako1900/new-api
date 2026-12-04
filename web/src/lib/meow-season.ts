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
export type MeowSeason = 'christmas'

/**
 * What the admin chose for the seasonal dress-up in System Settings → Site
 * (option `MeowSeasonTheme`, a JSON string that /api/status passes on as
 * `meow_season_theme`).
 */
export type MeowSeasonSetting = {
  /** Off: no snow, garland or Santa hat at any time. */
  enabled: boolean
  /**
   * ISO 8601 with an offset, or ''. With both set the theme shows exactly
   * from start to end; otherwise it follows the calendar (see `seasonAt`).
   */
  startsAt: string
  endsAt: string
}

export const DEFAULT_SEASON_SETTING: MeowSeasonSetting = {
  enabled: true,
  startsAt: '',
  endsAt: '',
}

const usableTime = (value: unknown): string =>
  typeof value === 'string' && !Number.isNaN(Date.parse(value)) ? value : ''

/** Read the saved option; anything missing or unusable falls back to the default. */
export function parseSeasonSetting(raw: unknown): MeowSeasonSetting {
  let value = raw
  if (typeof raw === 'string') {
    try {
      value = JSON.parse(raw)
    } catch {
      return DEFAULT_SEASON_SETTING
    }
  }
  if (typeof value !== 'object' || value === null) return DEFAULT_SEASON_SETTING
  const saved = value as Record<string, unknown>
  return {
    enabled: saved.enabled !== false,
    startsAt: usableTime(saved.startsAt),
    endsAt: usableTime(saved.endsAt),
  }
}

/**
 * MeowAPI seasonal dress-up (snow, garland, the cat's Santa hat). Switched
 * off by the admin: never. With a start and an end set by the admin: between
 * them. Otherwise by the calendar: 1 December through 2 January in the
 * visitor's local time, every year.
 */
export function seasonAt(
  now: number,
  setting: MeowSeasonSetting = DEFAULT_SEASON_SETTING
): MeowSeason | null {
  if (!setting.enabled) return null
  if (setting.startsAt !== '' && setting.endsAt !== '') {
    const showing =
      now >= Date.parse(setting.startsAt) && now < Date.parse(setting.endsAt)
    return showing ? 'christmas' : null
  }
  const date = new Date(now)
  const month = date.getMonth() + 1
  if (month === 12) return 'christmas'
  if (month === 1 && date.getDate() <= 2) return 'christmas'
  return null
}
