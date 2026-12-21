import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button } from '@/components/ui/button'

export function Snippet({
  title,
  code,
  filename,
}: {
  title: string
  code: string
  filename?: string
}) {
  const { t } = useTranslation()
  return (
    <div className='code'>
      <div className='row'>
        <span>{title}</span>
        <div className='flex'>
          {filename && (
            <Button
              size='sm'
              variant='outline'
              title={filename}
              render={
                <a
                  download={filename}
                  href={`data:text/plain;charset=utf-8,${encodeURIComponent(code)}`}
                />
              }
            >
              {t('Download template')}
            </Button>
          )}
          <CopyButton
            value={code}
            size='sm'
            aria-label={t('Copy')}
            iconClassName='size-3'
          >
            {t('Copy')}
          </CopyButton>
        </div>
      </div>
      <pre>{code}</pre>
    </div>
  )
}
