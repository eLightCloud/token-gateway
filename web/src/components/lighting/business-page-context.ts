import type { TFunction } from 'i18next'
import { createContext } from 'react'

type BusinessPage = {
  area: string
  guideRequested?: string
  description?: string
}
export const BusinessPageContext = createContext<BusinessPage | null>(null)

// Presentation only. Use exact routes so a new upstream page never inherits
// the instructions of a sibling, even if the two share a layout.
export function describePage(path: string, t: TFunction): BusinessPage | null {
  if (path.startsWith('/system-settings/')) {
    return {
      area: 'settings',
      description: t(
        'Manage site, authentication, billing, model, security and operations settings.'
      ),
    }
  }
  if (/^\/reseller\/(agents|customers)\/[^/]+$/.test(path)) {
    return { area: 'partners' }
  }
  if (path.startsWith('/reseller/observe/')) {
    return { area: 'analytics' }
  }
  switch (path) {
    case '/dashboard/overview':
      return {
        area: 'overview',
        description: t(
          'Monitor API traffic, service quality, usage and channel health.'
        ),
      }
    case '/playground':
      return {
        area: 'playground',
        description: t(
          'Test a model and its request parameters before using it in production.'
        ),
      }
    case '/keys':
      return {
        area: 'keys',
        description: t(
          'Manage API keys, quotas, model access and IP restrictions.'
        ),
      }
    case '/channels':
      return {
        area: 'channels',
        description: t(
          'Manage upstream connections, priorities and routing weights.'
        ),
      }
    case '/models/metadata':
      return {
        area: 'models',
        description: t(
          'Review catalog visibility, model metadata and channel bindings.'
        ),
      }
    case '/models/vendors':
      return {
        area: 'models',
        description: t(
          'Manage providers and the models associated with each one.'
        ),
      }
    case '/models/deployments':
      return {
        area: 'models',
        description: t(
          'Check deployment progress and manage running instances.'
        ),
      }
    case '/users':
      return {
        area: 'users',
        description: t(
          'Manage platform accounts, groups and administrative permissions.'
        ),
      }
    case '/redemption-codes':
      return {
        area: 'codes',
        description: t('Track available, redeemed and expired codes.'),
      }
    case '/subscriptions':
      return {
        area: 'plans',
        description: t(
          'Manage plan availability, renewal periods and usage limits.'
        ),
      }
    case '/system-info':
      return {
        area: 'operations',
        description: t(
          'Check gateway instances and background task execution.'
        ),
      }
    case '/task-plugins':
      return {
        area: 'operations',
        description: t('Manage installed plugins and browse the marketplace.'),
      }
    case '/request-processing':
      return { area: 'operations' }
    case '/reseller/agents':
      return {
        area: 'partners',
        description: t('Check reseller activation and service availability.'),
      }
    case '/reseller/customers':
      return {
        area: 'partners',
        description: t(
          'Find customer accounts and check their service status.'
        ),
      }
    case '/reseller/procurement':
      return {
        area: 'finance',
        description: t('Review statements for the selected period.'),
      }
    case '/reseller/billing':
      return {
        area: 'finance',
        description: t('Review customer usage by billing period.'),
      }
    case '/reseller/discounts':
      return {
        area: 'partners',
        description: t(
          'Review the procurement ratios applied to your account.'
        ),
      }
    case '/reconciliation':
      return {
        area: 'finance',
        description: t(
          'Select a billing period to reconcile usage and transaction records.'
        ),
      }
    case '/usage-logs/audit':
      return {
        area: 'logs',
        description: t(
          'Trace management actions by operator, time and result.'
        ),
      }
    case '/usage-logs/common':
      return {
        area: 'logs',
        description: t(
          'Search requests, image jobs and asynchronous tasks to check model responses.'
        ),
      }
    case '/usage-logs/task':
      return {
        area: 'logs',
        description: t('Check task progress, submission times and results.'),
      }
    case '/usage-logs/drawing':
      return {
        area: 'logs',
        description: t('Review image tasks and their results.'),
      }
    case '/dashboard/models':
      return {
        area: 'analytics',
        description: t(
          'Compare request volume and usage trends across models.'
        ),
      }
    case '/dashboard/flow':
      return {
        area: 'analytics',
        description: t('Inspect how requests flow through the gateway.'),
      }
    case '/dashboard/users':
      return {
        area: 'analytics',
        description: t(
          'Compare usage across accounts for the selected period.'
        ),
      }
    case '/wallet':
      return {
        area: 'finance',
        description: t(
          'Review your balance, subscriptions and transaction history.'
        ),
      }
    case '/seedance-assets':
      return {
        area: 'assets',
        description: t('Manage uploaded assets for video generation.'),
      }
    case '/organization/usage':
      return {
        area: 'organization',
        description: t(
          'Review usage attributed to your organization and its members.'
        ),
      }
    case '/admin/organizations':
      return {
        area: 'organization',
        description: t('Manage organizations, owners, members, and billing.'),
      }
    case '/organization/members':
      return { area: 'organization' }
    case '/organization/logs':
      return { area: 'organization' }
    case '/organization/invoice':
      return {
        area: 'organization',
        description: t(
          'Review recorded usage for the selected billing period.'
        ),
      }
    case '/profile':
    case '/security':
      return { area: 'account' }
    default:
      return null
  }
}
