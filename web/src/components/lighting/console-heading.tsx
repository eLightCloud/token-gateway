import { createContext, useContext, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

const ConsoleHeadingContext = createContext<HTMLDivElement | null>(null)

export function ConsoleHeadingProvider(props: {
  target: HTMLDivElement | null
  children: ReactNode
}) {
  return (
    <ConsoleHeadingContext value={props.target}>
      {props.children}
    </ConsoleHeadingContext>
  )
}

export function ConsoleHeading(props: { children: ReactNode }) {
  const target = useContext(ConsoleHeadingContext)
  return target ? createPortal(props.children, target) : props.children
}
