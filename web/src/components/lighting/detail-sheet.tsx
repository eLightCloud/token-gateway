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
import { cn } from '@/lib/utils'

type DetailSheetContentProps = {
  title: ReactNode
  category?: string
  description?: string
  descriptionVisible?: boolean
  headerActions?: ReactNode
  headerContent?: ReactNode
  wide?: boolean
  flush?: boolean
  bodyClassName?: string
  children: ReactNode
  footer?: ReactNode
}

type DetailSheetProps = DetailSheetContentProps & {
  open?: boolean
  onOpenChange?: (open: boolean) => void
  trigger?: ReactElement
}

export function DetailSheet(props: DetailSheetProps) {
  return (
    <Sheet open={props.open} onOpenChange={props.onOpenChange}>
      {props.trigger && <SheetTrigger render={props.trigger} />}
      <DetailSheetContent {...props} />
    </Sheet>
  )
}

export function DetailSheetContent(props: DetailSheetContentProps) {
  const titleId = useId()
  return (
    <SheetContent
      side='right'
      className={sideDrawerContentClassName('lighting-detail-sheet')}
      data-wide={props.wide || undefined}
    >
      <SheetHeader className={sideDrawerHeaderClassName('shrink-0')}>
        <div className='flex min-w-0 items-start justify-between gap-3'>
          <div className='min-w-0 flex-1'>
            {props.category && (
              <p className='detail-category'>{props.category}</p>
            )}
            <SheetTitle
              id={titleId}
              className='flex min-w-0 flex-wrap items-center gap-2 wrap-anywhere'
            >
              {props.title}
            </SheetTitle>
          </div>
          {props.headerActions && (
            <div className='shrink-0'>{props.headerActions}</div>
          )}
        </div>
        {props.headerContent}
        {props.description && (
          <SheetDescription
            className={cn(
              props.descriptionVisible
                ? 'max-h-24 overflow-y-auto text-xs leading-relaxed break-words'
                : 'sr-only'
            )}
          >
            {props.description}
          </SheetDescription>
        )}
      </SheetHeader>
      <section
        aria-labelledby={titleId}
        data-flush={props.flush || undefined}
        className={cn(
          sideDrawerFormClassName('lighting-detail-body'),
          props.bodyClassName
        )}
      >
        {props.children}
      </section>
      {props.footer && (
        <SheetFooter className={sideDrawerFooterClassName('shrink-0')}>
          {props.footer}
        </SheetFooter>
      )}
    </SheetContent>
  )
}
