import { Link } from '@tanstack/react-router'
import { BookOpen, Info } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { useIsSidebarModuleVisible } from '@/hooks/use-sidebar-config'

import { useInlineParameters } from '../hooks/use-inline-parameters'

export function PlaygroundWorkspace({
  parameters,
  children,
}: {
  parameters: ReactNode
  children: ReactNode
}) {
  const { t } = useTranslation()
  const inline = useInlineParameters()
  const guide = useIsSidebarModuleVisible('/dashboard/overview')
  return (
    <SectionPageLayout fixedContent>
      <SectionPageLayout.Title>{t('Playground')}</SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        {guide && (
          <Button
            variant='outline'
            render={
              <Link
                to='/dashboard/$section'
                params={{ section: 'overview' }}
                hash='setup-guide'
              />
            }
          >
            <BookOpen aria-hidden />
            {t('First request guide')}
          </Button>
        )}
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <div className='playground-workspace'>
          {inline && (
            <Alert className='console-notice' role='note' data-tone='info'>
              <Info aria-hidden />
              <AlertTitle>{t('Live model requests')}</AlertTitle>
              <AlertDescription>
                {t(
                  'Check the model and parameters before sending. Requests may consume your quota.'
                )}
              </AlertDescription>
            </Alert>
          )}
          <div className='playground-panels'>
            {inline && (
              <aside>
                <h2>{t('Request settings')}</h2>
                {parameters}
              </aside>
            )}
            <section>
              <h2>{t('Conversation')}</h2>
              {children}
            </section>
          </div>
        </div>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
