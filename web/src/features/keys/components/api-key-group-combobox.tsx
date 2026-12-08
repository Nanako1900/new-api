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
import { Check, ChevronsUpDown } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { GroupRatioBadge, GroupRatioHint } from '@/components/group-badge'
import { Button } from '@/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import type { GroupReferencePriceComparison } from '@/features/pricing/lib/reference-price'
import { useMediaQuery } from '@/hooks'
import { cn } from '@/lib/utils'

import {
  AUTO_GROUP_FRAME_CLASS_NAME,
  AutoGroupFlowBorder,
  ApiKeyGroupPriceBadge,
} from './auto-group-visuals'

export type ApiKeyGroupOption = {
  value: string
  label: string
  desc?: string
  ratio?: number | string
  comparison?: GroupReferencePriceComparison | null
}

type ApiKeyGroupComboboxProps = {
  options: ApiKeyGroupOption[]
  value?: string
  onValueChange: (value: string) => void
  placeholder?: string
  disabled?: boolean
  /** `compact` fits a list row: the trigger shows only the group name. */
  size?: 'default' | 'compact'
  className?: string
  'aria-label'?: string
}

export function ApiKeyGroupCombobox({
  options,
  value,
  onValueChange,
  placeholder,
  disabled,
  size = 'default',
  className,
  'aria-label': ariaLabel,
}: ApiKeyGroupComboboxProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [searchValue, setSearchValue] = useState('')
  const shouldReduceMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
  const selectedOption = options.find((option) => option.value === value)
  const isAutoSelected = selectedOption?.value === 'auto'
  const isCompact = size === 'compact'
  // A group the user can no longer pick still shows by name.
  const triggerLabel =
    selectedOption?.label || value || placeholder || t('Select a group')

  const filteredOptions = useMemo(() => {
    const search = searchValue.trim().toLowerCase()
    if (!search) return options

    return options.filter((option) => {
      return (
        option.value.toLowerCase().includes(search) ||
        option.label.toLowerCase().includes(search) ||
        option.desc?.toLowerCase().includes(search)
      )
    })
  }, [options, searchValue])

  const handleSelect = (selectedValue: string) => {
    onValueChange(selectedValue)
    setOpen(false)
    setSearchValue('')
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type='button'
            variant='outline'
            role='combobox'
            aria-expanded={open}
            aria-label={ariaLabel}
            data-auto-group-effect={isAutoSelected ? 'trigger' : undefined}
            disabled={disabled}
            className={cn(
              'border-input bg-muted/40 hover:bg-muted/55 hover:text-foreground active:bg-background data-popup-open:border-ring data-popup-open:bg-background data-popup-open:ring-ring/20 relative w-full justify-between text-start shadow-none transition-[background-color,border-color,box-shadow] duration-150 data-popup-open:ring-[3px]',
              isCompact
                ? 'h-8 gap-1.5 rounded-lg px-2.5 text-[13px] font-semibold'
                : 'h-auto min-h-14 gap-2 rounded-lg px-3 py-2 sm:min-h-20 sm:gap-3 sm:px-4 sm:py-3',
              isAutoSelected &&
                cn(
                  AUTO_GROUP_FRAME_CLASS_NAME,
                  'hover:border-primary/55 data-popup-open:border-primary/55 data-popup-open:ring-primary/20'
                ),
              className
            )}
          />
        }
      >
        {isAutoSelected && (
          <AutoGroupFlowBorder shouldReduceMotion={shouldReduceMotion} />
        )}
        {isCompact ? (
          <span className='min-w-0 flex-1 truncate'>{triggerLabel}</span>
        ) : (
          <span className='flex min-w-0 flex-1 flex-wrap items-center justify-between gap-2 sm:gap-3'>
            <span className='min-w-0'>
              <span className='flex min-w-0 items-center gap-2'>
                <span className='min-w-0 truncate font-medium'>
                  {triggerLabel}
                </span>
                <GroupRatioBadge
                  ratio={isAutoSelected ? undefined : selectedOption?.ratio}
                />
              </span>
              {selectedOption?.desc && (
                <span className='text-muted-foreground block truncate text-[11px] sm:text-xs'>
                  {selectedOption.desc}
                </span>
              )}
            </span>
            <span className='max-w-full'>
              <ApiKeyGroupPriceBadge
                ratio={selectedOption?.ratio}
                comparison={selectedOption?.comparison}
                isAuto={isAutoSelected}
                shouldReduceMotion={shouldReduceMotion}
              />
            </span>
          </span>
        )}
        <ChevronsUpDown
          aria-hidden='true'
          className='size-4 shrink-0 opacity-50'
        />
      </PopoverTrigger>
      <PopoverContent
        className={cn(
          // Capped at the room beside the trigger: only the option list
          // shrinks, so the search box and the hint stay in view.
          'data-closed:zoom-out-100 data-open:zoom-in-100 data-[side=bottom]:slide-in-from-top-0 data-[side=left]:slide-in-from-right-0 data-[side=right]:slide-in-from-left-0 data-[side=top]:slide-in-from-bottom-0 max-h-(--available-height) overflow-hidden rounded-xl p-0 shadow-lg data-closed:duration-75 data-open:duration-100',
          isCompact
            ? 'w-[max(var(--anchor-width),20rem)]'
            : 'w-[var(--anchor-width)]'
        )}
        align='start'
        onWheel={(event) => event.stopPropagation()}
        onTouchMove={(event) => event.stopPropagation()}
        onPointerDown={(event) => event.stopPropagation()}
      >
        <Command className='min-h-0' shouldFilter={false}>
          <CommandInput
            placeholder={t('Search...')}
            value={searchValue}
            onValueChange={setSearchValue}
          />
          <CommandList className='max-h-[360px]'>
            <CommandEmpty>{t('No group found.')}</CommandEmpty>
            <CommandGroup>
              {filteredOptions.map((option) => {
                const isAutoOption = option.value === 'auto'

                return (
                  <CommandItem
                    key={option.value}
                    value={option.value}
                    data-auto-group-effect={isAutoOption ? 'option' : undefined}
                    onSelect={() => handleSelect(option.value)}
                    className={cn(
                      // The leading Check marks the selection, so hide the
                      // item's own trailing tick: it would wrap to a blank
                      // row below the full-width price badge.
                      'data-[selected=true]:bg-muted flex-wrap items-start gap-3 rounded-lg px-3 py-3 transition-colors [&>svg:last-child]:hidden',
                      isAutoOption &&
                        cn(
                          AUTO_GROUP_FRAME_CLASS_NAME,
                          'border-primary/35 data-[selected=true]:border-primary/55'
                        )
                    )}
                  >
                    {isAutoOption && (
                      <AutoGroupFlowBorder
                        shouldReduceMotion={shouldReduceMotion}
                      />
                    )}
                    <Check
                      aria-hidden='true'
                      className={cn(
                        'mt-0.5 size-4',
                        value === option.value ? 'opacity-100' : 'opacity-0'
                      )}
                    />
                    <span className='min-w-0 flex-1'>
                      <span className='flex min-w-0 items-center gap-2'>
                        <span className='min-w-0 truncate font-medium'>
                          {option.label}
                        </span>
                        <GroupRatioBadge
                          ratio={isAutoOption ? undefined : option.ratio}
                        />
                      </span>
                      {option.desc && (
                        <span className='text-muted-foreground block truncate text-xs'>
                          {option.desc}
                        </span>
                      )}
                    </span>
                    {(isAutoOption ||
                      (option.comparison && option.comparison.factor < 1)) && (
                      <span
                        className={cn(
                          'max-w-full basis-full pl-7',
                          // The narrow list keeps the badge under the name.
                          !isCompact && 'sm:basis-auto sm:pl-0'
                        )}
                      >
                        <ApiKeyGroupPriceBadge
                          ratio={option.ratio}
                          comparison={option.comparison}
                          isAuto={isAutoOption}
                          shouldReduceMotion={shouldReduceMotion}
                        />
                      </span>
                    )}
                  </CommandItem>
                )
              })}
            </CommandGroup>
          </CommandList>
        </Command>
        <GroupRatioHint className='text-muted-foreground block shrink-0 border-t px-3 py-2 text-xs' />
      </PopoverContent>
    </Popover>
  )
}
