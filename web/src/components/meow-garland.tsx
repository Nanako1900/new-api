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
import type { CSSProperties } from 'react'

import garland from '@/assets/meow/xmas-garland.svg'
import { useMeowSeason } from '@/hooks/use-meow-season'
import { cn } from '@/lib/utils'

type MeowGarlandProps = {
  /**
   * `top`: along the top edge of the window, behind the header's contents
   * (public pages, where the header floats). `below`: hanging from the bottom
   * edge of the header bar (console).
   */
  placement: 'top' | 'below'
}

/**
 * MeowAPI: a pine garland with fairy lights and holly across the page during
 * the Christmas season. Decorative only: it never takes clicks. The picture
 * is one repeating tile; the lights' glow and twinkle are drawn in meow.css.
 * Mount it inside a positioned header.
 */
export function MeowGarland(props: MeowGarlandProps) {
  const season = useMeowSeason()

  if (season !== 'christmas') return null

  return (
    <span
      aria-hidden='true'
      className={cn(
        'meow-garland',
        props.placement === 'top' ? 'meow-garland-top' : 'meow-garland-below'
      )}
      style={{ '--garland': `url("${garland}")` } as CSSProperties}
    />
  )
}
