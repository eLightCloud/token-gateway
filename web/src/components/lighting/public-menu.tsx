import { Link } from '@tanstack/react-router'
import { Menu, X } from 'lucide-react'
import type { MouseEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { NavLinkItem } from '@/components/layout/components/nav-link-item'
import type { TopNavLink } from '@/components/layout/types'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetTitle,
  SheetTrigger,
} from '@/components/ui/sheet'
import { cn } from '@/lib/utils'

interface PublicMenuProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  links: TopNavLink[]
  pathname: string
  onNavigate: (
    event: MouseEvent<HTMLAnchorElement>,
    link: TopNavLink,
    closeMobile: boolean
  ) => void
  showAuthButtons: boolean
  signedIn: boolean
}

export function PublicMenu(props: PublicMenuProps) {
  const { t } = useTranslation()
  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      <SheetTrigger
        render={
          <Button
            variant='ghost'
            size='icon'
            className='size-11'
            data-public-header-mobile-trigger
            aria-label={t('Toggle navigation menu')}
          />
        }
      >
        <Menu aria-hidden />
      </SheetTrigger>
      <SheetContent
        showCloseButton={false}
        className='w-[min(90vw,22rem)] gap-3 overflow-y-auto p-4 motion-reduce:transition-none'
      >
        <div className='flex items-center justify-between border-b pb-2'>
          <SheetTitle>{t('Navigation')}</SheetTitle>
          <SheetClose
            render={
              <Button
                variant='ghost'
                size='icon'
                className='size-11'
                aria-label={t('Close menu')}
              />
            }
          >
            <X aria-hidden />
          </SheetClose>
        </div>
        <nav className='flex flex-col gap-1'>
          {props.links.map((link) => (
            <NavLinkItem
              key={link.href}
              link={{ ...link, title: t(link.title) }}
              onClick={(event) => props.onNavigate(event, link, true)}
              className={cn(
                'hover:bg-muted flex min-h-11 items-center rounded-lg px-3 font-medium',
                props.pathname === link.href && 'bg-accent text-primary'
              )}
            />
          ))}
        </nav>
        {props.showAuthButtons && (
          <Button
            className='mt-auto min-h-11'
            render={
              <Link
                to={props.signedIn ? '/dashboard' : '/sign-in'}
                onClick={() => props.onOpenChange(false)}
              />
            }
          >
            {props.signedIn ? t('Open console') : t('Sign in')}
          </Button>
        )}
      </SheetContent>
    </Sheet>
  )
}
