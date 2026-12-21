import { useId, type ReactElement, type ReactNode } from 'react'

import {
  sideDrawerContentClassName,
  sideDrawerHeaderClassName,
  sideDrawerFormClassName,
  sideDrawerFooterClassName,
} from '@/components/drawer-layout'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from '@/components/ui/sheet'

type DetailSheetProps = {
  open?: boolean
  onOpenChange?: (open: boolean) => void
  trigger?: ReactElement
  title: ReactNode
  category?: string
  description?: string
  wide?: boolean
  children: ReactNode
  footer?: ReactNode
}

export function DetailSheet(props: DetailSheetProps) {
  const titleId = useId()
  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      {props.trigger && <SheetTrigger render={props.trigger} />}
      <SheetContent
        side='right'
        className={sideDrawerContentClassName('lighting-detail-sheet')}
        data-wide={props.wide || undefined}
      >
        <SheetHeader className={sideDrawerHeaderClassName('shrink-0')}>
          {props.category && (
            <p className='detail-category'>{props.category}</p>
          )}
          <SheetTitle
            id={titleId}
            className='flex min-w-0 flex-wrap items-center gap-2 wrap-anywhere'
          >
            {props.title}
          </SheetTitle>
          {props.description && (
            <SheetDescription className='sr-only'>
              {props.description}
            </SheetDescription>
          )}
        </SheetHeader>
        <section
          aria-labelledby={titleId}
          className={sideDrawerFormClassName('lighting-detail-body')}
        >
          {props.children}
        </section>
        {props.footer && (
          <SheetFooter className={sideDrawerFooterClassName('shrink-0')}>
            {props.footer}
          </SheetFooter>
        )}
      </SheetContent>
    </Sheet>
  )
}
