import { DEFAULT_LOGO } from '@/lib/constants'

export function Brand(props: {
  name: string
  logo?: string
  console?: boolean
}) {
  return (
    <span className='lighting-brand'>
      <img className='lighting-mark' alt='' src={props.logo || DEFAULT_LOGO} />
      <span>
        <strong>{props.name}</strong>
        <small>
          {props.console ? 'Enterprise AI Platform' : 'Enterprise AI Access'}
        </small>
      </span>
    </span>
  )
}
