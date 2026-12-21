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
import { useLocation } from '@tanstack/react-router'
import { AnimatePresence, motion, useReducedMotion } from 'motion/react'

import {
  ConsoleBrand,
  ConsoleFooter,
  ConsoleScope,
} from '@/components/lighting/console-frame'
import { SidebarDirectory } from '@/components/lighting/sidebar-directory'
import { Sidebar, SidebarContent, SidebarRail } from '@/components/ui/sidebar'
import { useLayout } from '@/context/layout-provider'
import { useSidebarView } from '@/hooks/use-sidebar-view'
import { MOTION_TRANSITION, MOTION_VARIANTS } from '@/lib/motion'

import { SidebarViewHeader } from './sidebar-view-header'

/**
 * Application sidebar.
 *
 * Settings renders its directory in the content area. Additional nested
 * views may still replace the main navigation.
 *
 * Architecture:
 *   - View resolution + filtering: {@link useSidebarView}
 *   - View registry: `layout/lib/sidebar-view-registry.ts`
 *   - Per-view header: {@link SidebarViewHeader}
 *
 * Adding a new nested view only requires registering a {@link SidebarView}
 * in the registry; this component requires no changes.
 */
export function AppSidebar() {
  const { collapsible, variant } = useLayout()
  const { key, view, navGroups } = useSidebarView(true)
  const path = useLocation({ select: (location) => location.pathname })
  const shouldReduce = useReducedMotion()

  return (
    <Sidebar collapsible={collapsible} variant={variant}>
      <ConsoleBrand />
      {view && <SidebarViewHeader view={view} />}

      <SidebarContent className='py-2'>
        {!view && <ConsoleScope />}
        <AnimatePresence mode='wait' initial={false}>
          <motion.div
            key={key}
            initial={
              shouldReduce ? false : MOTION_VARIANTS.sidebarSlide.initial
            }
            animate={MOTION_VARIANTS.sidebarSlide.animate}
            exit={shouldReduce ? undefined : MOTION_VARIANTS.sidebarSlide.exit}
            transition={MOTION_TRANSITION.fast}
            className='flex flex-col'
          >
            <SidebarDirectory key={path} groups={navGroups} />
          </motion.div>
        </AnimatePresence>
      </SidebarContent>

      <ConsoleFooter
        overview={navGroups.some((g) =>
          g.items.some((i) => i.url === '/dashboard/overview')
        )}
      />
      <SidebarRail />
    </Sidebar>
  )
}
