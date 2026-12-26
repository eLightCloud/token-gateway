import type { MouseEvent } from 'react'

export function revealSettingsSubmenu(event: MouseEvent<HTMLDivElement>): void {
  if (!(event.target instanceof Element)) return
  const trigger = event.target.closest('button[aria-expanded="false"]')
  const directory = event.currentTarget.closest<HTMLElement>(
    '.settings-directory'
  )
  if (!trigger || !directory) return

  // Base UI mounts the panel on activation and animates its height from zero.
  requestAnimationFrame(async () => {
    const id = trigger.getAttribute('aria-controls')
    const panel = id && directory.querySelector(`[id="${id}"]`)
    if (!panel) return

    const animations = panel.getAnimations?.() ?? []
    await Promise.allSettled(animations.map((animation) => animation.finished))
    if (
      !panel.isConnected ||
      trigger.getAttribute('aria-expanded') !== 'true'
    ) {
      return
    }

    const bounds = directory.getBoundingClientRect()
    const search = directory.querySelector('.lighting-menu-search')
    const top = search?.getBoundingClientRect().bottom ?? bounds.top
    const overflow = panel.getBoundingClientRect().bottom - bounds.bottom
    // A long group should start below the sticky search, even on small screens.
    const roomAbove = trigger.getBoundingClientRect().top - top
    directory.scrollTop += Math.min(Math.max(0, overflow), roomAbove)
  })
}
