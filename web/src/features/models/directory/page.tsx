import { getRouteApi, useNavigate } from '@tanstack/react-router'
import { Eye, Plus, Settings2, ArrowDownWideNarrow } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { StaticDataTable } from '@/components/data-table'
import { Dialog } from '@/components/dialog'
import { SectionPageLayout } from '@/components/layout'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useModelCatalog } from '@/features/pricing/hooks/use-model-catalog'
import {
  hasPermission,
  ADMIN_PERMISSION_ACTIONS,
} from '@/lib/admin-permissions'
import { formatNumber } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { ROLE } from '@/lib/roles'
import { useAuthStore } from '@/stores/auth-store'

import { ModelSquareOrderDialog } from '../components/dialogs/model-square-order-dialog'
import {
  type Directory,
  type DirectoryModel,
  type Supplier,
  channelName,
  linkedSupplier,
  useDirectory,
} from './data'
import { ModelEditor, VisibilitySettings } from './model-editor'
import { Related } from './related'
import { SupplierEditor } from './supplier-editor'

const route = getRouteApi('/_authenticated/models/$section')
export function DirectoryPage() {
  const { t } = useTranslation()
  const { data, isError, refetch } = useDirectory()
  const { section } = route.useParams()
  if (!data) {
    return (
      <div className='p-6'>
        {isError ? (
          <Button onClick={() => void refetch()}>{t('Retry')}</Button>
        ) : (
          t('Loading...')
        )}
      </div>
    )
  }
  return (
    <Workspace key={section} suppliers={section === 'vendors'} data={data} />
  )
}

function Workspace({
  suppliers,
  data,
}: {
  suppliers: boolean
  data: Directory
}) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { detail } = route.useSearch()
  const user = useAuthStore((s) => s.auth.user)
  const root = user?.role === ROLE.SUPER_ADMIN
  const editable = hasPermission(
    user,
    'channel',
    ADMIN_PERMISSION_ACTIONS.SENSITIVE_WRITE
  )
  const [dialog, setDialog] = useState<'visibility' | 'order' | 'preview'>()
  const [editor, setEditor] = useState<{
    supplier: Supplier
    focus?: string
    data: Directory
  }>()
  const [search, setSearch] = useState('')
  const [supplier, setSupplier] = useState('')
  const [brand, setBrand] = useState('')
  const [region, setRegion] = useState('')
  const [filter, setFilter] = useState('')
  const [visibility, setVisibility] = useState('')
  const [availability, setAvailability] = useState('')
  const [page, setPage] = useState(1)
  const models = Object.values(data.catalog.models)
  const selected =
    detail && Object.hasOwn(data.catalog.models, detail)
      ? data.catalog.models[detail]
      : undefined
  const showModel = (id?: string) =>
    void navigate({
      to: '/models/$section',
      params: { section: 'metadata' },
      search: { detail: id },
    })
  const showChannel = (id: number) =>
    void navigate({ to: '/channels', search: { edit: id } })
  const channelItem = (id: number) => ({
    id,
    label: channelName(data, id),
    detail: linkedSupplier(data, id)?.name,
    select: () => showChannel(id),
  })
  const unassigned = data.catalog.channels.filter(
    (c) => !data.supply.bindings[c.id]
  )
  const regions = {
    domestic: t('Domestic'),
    overseas: t('Overseas'),
    unclassified: t('Unclassified'),
  }
  const groups = [
    { key: '', label: t('All models'), match: () => true },
    {
      key: 'visitor',
      label: t('Visible to visitors'),
      match: (m: DirectoryModel) => m.visitor,
    },
    {
      key: 'hidden',
      label: t('Hidden from catalog'),
      match: (m: DirectoryModel) => m.hidden,
    },
    {
      key: 'offline',
      label: t('No available channels'),
      match: (m: DirectoryModel) => !m.available,
    },
    {
      key: 'unknown',
      label: t('Manufacturer needs review'),
      match: (m: DirectoryModel) => !m.manufacturer,
    },
  ]
  const matches = (values: string[]) =>
    values.join(' ').toLowerCase().includes(search.trim().toLowerCase())
  const rows = models.filter((m) => {
    if (
      (brand && brand !== m.manufacturer) ||
      (region && region !== m.region)
    ) {
      return false
    }
    if (
      supplier &&
      !m.sources.some(
        (s) => data.supply.bindings[s.channel]?.supplier === supplier
      )
    ) {
      return false
    }
    if (
      (visibility === 'follow' && m.hidden) ||
      (visibility === 'hidden' && !m.hidden) ||
      (visibility === 'visible' && !m.visitor) ||
      (visibility === 'excluded' && m.visitor)
    ) {
      return false
    }
    if (
      (availability === 'active' && !m.available) ||
      (availability === 'inactive' && m.available) ||
      (availability === 'partial' &&
        (!m.available || m.sources.every((s) => s.enabled)))
    ) {
      return false
    }
    if (!groups.find((g) => g.key === filter)?.match(m)) return false
    return matches([
      m.id,
      m.display_name,
      m.tags,
      m.manufacturer,
      ...m.sources.flatMap((s) => [
        s.target,
        channelName(data, s.channel),
        linkedSupplier(data, s.channel)?.name || '',
      ]),
    ])
  })
  const linked = (id: string) =>
    data.catalog.channels.filter(
      (c) => data.supply.bindings[c.id]?.supplier === id
    )
  const vendors = data.supply.suppliers.filter((s) =>
    matches([
      s.name,
      s.alias,
      s.remark,
      s.console,
      ...s.addresses.flatMap((a) => [a.name, a.url]),
      ...linked(s.id).flatMap((c) => [c.name, ...c.models]),
    ])
  )
  const size = 20
  const pages = Math.max(1, Math.ceil(rows.length / size))
  const current = Math.min(page, pages)
  const reset = () => {
    setSearch('')
    setBrand('')
    setSupplier('')
    setRegion('')
    setFilter('')
    setVisibility('')
    setAvailability('')
    setPage(1)
  }
  const placeholder = suppliers
    ? t('Search suppliers, addresses or channels')
    : t('Search models, IDs, suppliers or channels')
  const empty = t('No results found')
  return (
    <>
      <SectionPageLayout stackActionsOnMobile>
        <SectionPageLayout.Title>
          {t('Models and suppliers')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          {suppliers ? (
            editable && (
              <Button
                size='sm'
                onClick={() =>
                  setEditor({
                    data,
                    supplier: {
                      id: '',
                      name: '',
                      alias: '',
                      remark: '',
                      console: '',
                      addresses: [{ id: '', name: '', url: '' }],
                    },
                  })
                }
              >
                <Plus />
                {t('Add supplier')}
              </Button>
            )
          ) : (
            <>
              <Button
                variant='outline'
                size='sm'
                onClick={() => setDialog('preview')}
              >
                <Eye />
                {t('Preview catalog')}
              </Button>
              {root && (
                <Button
                  variant='outline'
                  size='sm'
                  onClick={() => setDialog('order')}
                >
                  <ArrowDownWideNarrow />
                  {t('Model square order')}
                </Button>
              )}
              <Button size='sm' onClick={() => setDialog('visibility')}>
                <Settings2 />
                {t('Catalog visibility')}
              </Button>
            </>
          )}
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <div className='min-w-0 space-y-4'>
            <Tabs
              value={suppliers ? 'vendors' : 'metadata'}
              onValueChange={(section) =>
                void navigate({
                  to: '/models/$section',
                  params: { section },
                  search: {},
                })
              }
            >
              <TabsList>
                <TabsTrigger value='metadata'>{t('Model catalog')}</TabsTrigger>
                <TabsTrigger value='vendors'>{t('Suppliers')}</TabsTrigger>
              </TabsList>
            </Tabs>
            {!suppliers && (
              <div className='grid grid-cols-2 gap-2 md:grid-cols-5'>
                {groups.map((g) => (
                  <Button
                    key={g.key}
                    variant='outline'
                    className='aria-pressed:border-primary aria-pressed:text-primary h-auto justify-between gap-1 px-3 py-4 text-start whitespace-normal'
                    aria-pressed={filter === g.key}
                    onClick={() => {
                      reset()
                      setFilter(g.key)
                    }}
                  >
                    {g.label}
                    <strong className='text-lg tabular-nums'>
                      {formatNumber(models.filter(g.match).length)}
                    </strong>
                  </Button>
                ))}
              </div>
            )}
            <div className='bg-card min-w-0 overflow-hidden rounded-xl border shadow-xs'>
              <div className='flex flex-wrap items-center gap-2 p-4'>
                <Input
                  type='search'
                  aria-label={placeholder}
                  placeholder={placeholder}
                  value={search}
                  onChange={(e) => {
                    setSearch(e.target.value)
                    setPage(1)
                  }}
                  className='w-full sm:w-72'
                />
                {suppliers ? (
                  <div className='ms-auto flex max-w-full items-center gap-2 text-sm'>
                    <span className='shrink-0'>
                      {t('Unassigned channels')} ·{' '}
                      {formatNumber(unassigned.length)}
                    </span>
                    <Related
                      title={t('Unassigned channels')}
                      items={unassigned.map((c) => channelItem(c.id))}
                    />
                  </div>
                ) : (
                  <>
                    <NativeSelect
                      aria-label={t('Model manufacturer')}
                      value={brand}
                      onChange={(e) => {
                        setBrand(e.target.value)
                        setPage(1)
                      }}
                    >
                      <option value=''>{t('All manufacturers')}</option>
                      {data.catalog.manufacturers.map((b) => (
                        <option key={b}>{b}</option>
                      ))}
                    </NativeSelect>
                    <NativeSelect
                      aria-label={t('Supplier')}
                      value={supplier}
                      onChange={(e) => {
                        setSupplier(e.target.value)
                        setPage(1)
                      }}
                    >
                      <option value=''>{t('All suppliers')}</option>
                      {data.supply.suppliers.map((s) => (
                        <option key={s.id} value={s.id}>
                          {s.name}
                        </option>
                      ))}
                    </NativeSelect>
                    <NativeSelect
                      aria-label={t('Region')}
                      value={region}
                      onChange={(e) => {
                        setRegion(e.target.value)
                        setPage(1)
                      }}
                    >
                      <option value=''>{t('All regions')}</option>
                      {Object.entries(regions).map(([key, label]) => (
                        <option key={key} value={key}>
                          {label}
                        </option>
                      ))}
                    </NativeSelect>
                    <NativeSelect
                      aria-label={t('Catalog status')}
                      value={visibility}
                      onChange={(e) => {
                        setVisibility(e.target.value)
                        setPage(1)
                      }}
                    >
                      <option value=''>{t('Catalog status')}</option>
                      <option value='follow'>{t('Global settings')}</option>
                      <option value='hidden'>{t('Hidden from catalog')}</option>
                      <option value='visible'>
                        {t('Visible to visitors')}
                      </option>
                      <option value='excluded'>
                        {t('Hidden from visitors')}
                      </option>
                    </NativeSelect>
                    <NativeSelect
                      aria-label={t('Channel status')}
                      value={availability}
                      onChange={(e) => {
                        setAvailability(e.target.value)
                        setPage(1)
                      }}
                    >
                      <option value=''>{t('Channel status')}</option>
                      <option value='active'>{t('Available')}</option>
                      <option value='partial'>
                        {t('Some channels unavailable')}
                      </option>
                      <option value='inactive'>
                        {t('No available channels')}
                      </option>
                    </NativeSelect>
                    <Button variant='ghost' size='sm' onClick={reset}>
                      {t('Reset')}
                    </Button>
                  </>
                )}
              </div>
              {suppliers ? (
                <StaticDataTable
                  data={vendors}
                  getRowKey={(s) => s.id}
                  emptyContent={empty}
                  tableClassName='min-w-[850px] table-fixed [&_td]:py-4'
                  columns={[
                    {
                      id: 'name',
                      header: t('Supplier'),
                      cell: (s) => (
                        <div className='truncate font-semibold'>
                          {s.name}
                          <div className='text-muted-foreground truncate text-xs font-normal'>
                            {s.alias || s.remark}
                          </div>
                        </div>
                      ),
                    },
                    {
                      id: 'addresses',
                      header: t('API addresses'),
                      cell: (s) => (
                        <Related
                          title={t('API addresses')}
                          items={s.addresses.map((a) => ({
                            label: a.url,
                            detail: a.name,
                            select: () =>
                              setEditor({ data, supplier: s, focus: a.id }),
                          }))}
                        />
                      ),
                    },
                    {
                      id: 'channels',
                      header: t('Linked channels'),
                      cell: (s) => (
                        <Related
                          title={t('Linked channels')}
                          items={linked(s.id).map((c) => channelItem(c.id))}
                        />
                      ),
                    },
                    {
                      id: 'models',
                      header: t('Covered models'),
                      cell: (s) => (
                        <Related
                          title={t('Covered models')}
                          items={models
                            .filter((m) =>
                              m.sources.some(
                                (r) =>
                                  data.supply.bindings[r.channel]?.supplier ===
                                  s.id
                              )
                            )
                            .map((m) => ({
                              id: m.id,
                              label: m.display_name || m.id,
                              detail: m.display_name ? m.id : undefined,
                              select: () => showModel(m.id),
                            }))}
                        />
                      ),
                    },
                    {
                      id: 'edit',
                      header: t('Actions'),
                      className: 'w-24 text-end',
                      cell: (s) => (
                        <Button
                          variant='link'
                          size='sm'
                          onClick={() => setEditor({ data, supplier: s })}
                        >
                          {editable ? t('Edit') : t('View')}
                        </Button>
                      ),
                    },
                  ]}
                />
              ) : (
                <>
                  <StaticDataTable
                    data={rows.slice((current - 1) * size, current * size)}
                    getRowKey={(m) => m.id}
                    emptyContent={empty}
                    tableClassName='min-w-[1040px] table-fixed [&_td]:py-3'
                    columns={[
                      {
                        id: 'name',
                        header: t('Model name / ID'),
                        className: 'w-[23%]',
                        cell: (m) => (
                          <button
                            type='button'
                            onClick={() => showModel(m.id)}
                            className='hover:text-primary flex max-w-full cursor-pointer items-center gap-2 text-start'
                          >
                            {m.icon && getLobeIcon(m.icon, 24)}
                            <span className='min-w-0 truncate font-semibold'>
                              {m.display_name || m.id}
                              {m.display_name && (
                                <span className='text-muted-foreground block truncate font-mono text-xs font-normal'>
                                  {m.id}
                                </span>
                              )}
                            </span>
                          </button>
                        ),
                      },
                      {
                        id: 'brand',
                        header: t('Model manufacturer'),
                        cell: (m) => m.manufacturer || t('Needs review'),
                      },
                      {
                        id: 'region',
                        header: t('Region'),
                        className: 'w-24',
                        cell: (m) => regions[m.region],
                      },
                      {
                        id: 'supplier',
                        header: t('Supplier'),
                        cell: (m) => (
                          <Related
                            title={t('Suppliers')}
                            items={[
                              ...new Set(
                                m.sources.map((s) =>
                                  linkedSupplier(data, s.channel)
                                )
                              ),
                            ].flatMap((s) =>
                              s
                                ? [
                                    {
                                      label: s.name,
                                      select: () =>
                                        setEditor({ data, supplier: s }),
                                    },
                                  ]
                                : []
                            )}
                          />
                        ),
                      },
                      {
                        id: 'sources',
                        header: t('Source channels'),
                        cell: (m) => (
                          <Related
                            title={t('Source channels')}
                            items={m.sources.map((s) => ({
                              ...channelItem(s.channel),
                              detail: [
                                s.target,
                                s.enabled ? t('Available') : t('Unavailable'),
                              ].join(' · '),
                            }))}
                          />
                        ),
                      },
                      {
                        id: 'status',
                        header: t('Catalog status'),
                        cell: (m) => (
                          <Badge variant='secondary'>
                            {m.hidden ? t('Hidden') : t('Global settings')}
                          </Badge>
                        ),
                      },
                      {
                        id: 'visitor',
                        header: t('Visitor view'),
                        cell: (m) => {
                          if (m.hidden) return t('Hidden')
                          if (!m.available) return t('No available channels')
                          if (m.visitor) return t('Visible')
                          if (
                            data.visibility.domestic_only &&
                            m.region !== 'domestic'
                          ) {
                            return t('Domestic only')
                          }
                          return t('Unavailable')
                        },
                      },
                      {
                        id: 'edit',
                        header: t('Actions'),
                        className: 'w-20 text-end',
                        cell: (m) => (
                          <Button
                            size='sm'
                            variant='link'
                            onClick={() => showModel(m.id)}
                          >
                            {t('Edit')}
                          </Button>
                        ),
                      },
                    ]}
                  />
                  <div className='flex items-center justify-end gap-3 border-t p-3 text-sm'>
                    <span className='me-auto'>
                      {t('Models')} · {formatNumber(rows.length)}
                    </span>
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={current === 1}
                      onClick={() => setPage(current - 1)}
                    >
                      {t('Previous page')}
                    </Button>
                    {formatNumber(current)} / {formatNumber(pages)}
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={current === pages}
                      onClick={() => setPage(current + 1)}
                    >
                      {t('Next page')}
                    </Button>
                  </div>
                </>
              )}
            </div>
          </div>
        </SectionPageLayout.Content>
      </SectionPageLayout>
      {editor && (
        <SupplierEditor
          {...editor}
          editable={editable}
          close={() => setEditor(undefined)}
        />
      )}
      {selected && (
        <ModelEditor
          key={selected.id}
          data={data}
          model={selected}
          close={() => showModel()}
        />
      )}
      {dialog === 'visibility' && (
        <VisibilitySettings
          root={root}
          data={data}
          close={() => setDialog(undefined)}
        />
      )}
      {dialog === 'order' && (
        <ModelSquareOrderDialog
          open
          onOpenChange={() => setDialog(undefined)}
        />
      )}
      {dialog === 'preview' && (
        <Preview data={data} close={() => setDialog(undefined)} />
      )}
    </>
  )
}
function Preview({ data, close }: { data: Directory; close: () => void }) {
  const { t } = useTranslation()
  const { models, modelOrder, isLoading, error } = useModelCatalog()
  const [visitor, setVisitor] = useState(true)
  const ids = new Set(models.map((m) => m.model_name))
  const order = (visitor ? data.recommended : modelOrder?.recommended) ?? []
  const ranks = new Map(order.map((id, i) => [id, i]))
  const shown = Object.values(data.catalog.models)
    .filter((m) => (visitor ? m.visitor : ids.has(m.id)))
    .sort(
      (a, b) =>
        (ranks.get(a.id) ?? order.length) - (ranks.get(b.id) ?? order.length)
    )
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v) close()
      }}
      title={t('Preview catalog')}
    >
      <Tabs
        value={visitor ? 'visitor' : 'account'}
        onValueChange={(v) => setVisitor(v === 'visitor')}
      >
        <TabsList>
          <TabsTrigger value='visitor'>{t('Visitor')}</TabsTrigger>
          <TabsTrigger value='account'>{t('My account')}</TabsTrigger>
        </TabsList>
      </Tabs>
      {!visitor && (isLoading || error) ? (
        <p>{error ? t('Failed to load data') : t('Loading...')}</p>
      ) : (
        <div className='mt-4 divide-y'>
          {!shown.length && t('No results found')}
          {shown.map((m) => (
            <div className='flex justify-between gap-4 py-2 text-sm' key={m.id}>
              <span className='break-all'>{m.display_name || m.id}</span>
              {m.manufacturer}
            </div>
          ))}
        </div>
      )}
    </Dialog>
  )
}
