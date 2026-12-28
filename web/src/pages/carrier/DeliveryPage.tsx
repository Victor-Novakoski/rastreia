import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { Alert } from '../../components/Alert'
import { DeliveryForm } from '../../components/DeliveryForm'
import { EventForm } from '../../components/EventForm'
import { StatusBadge } from '../../components/StatusBadge'
import { StatusIcon } from '../../components/StatusIcon'
import { LoadError, Loading } from '../../components/States'
import { ApiError, errorMessage } from '../../lib/api'
import { useAuth } from '../../lib/auth'
import {
  addEvent,
  getDelivery,
  listEvents,
  updateDelivery,
  type Delivery,
  type DeliveryInput,
} from '../../lib/deliveries'
import { fieldErrors } from '../../lib/fields'
import { formatDateTime } from '../../lib/format'
import { useDrivers } from '../../lib/queries'
import { statusInfo, toneClasses, type Status } from '../../lib/status'

export function DeliveryPage() {
  const id = Number(useParams().id)
  const { api } = useAuth()
  const delivery = useQuery({
    queryKey: ['delivery', id],
    queryFn: ({ signal }) => getDelivery(api, id, signal),
    enabled: Number.isInteger(id) && id > 0,
  })

  return (
    <div className="max-w-4xl">
      <Link to="/transportadora/entregas" className="text-sm font-medium text-brand-700 hover:underline">
        ← Entregas
      </Link>
      {!Number.isInteger(id) || id <= 0 || (delivery.error instanceof ApiError && delivery.error.status === 404) ? (
        <p className="mt-4 text-lg font-semibold">Entrega não encontrada.</p>
      ) : delivery.isPending ? (
        <Loading label="Carregando entrega" />
      ) : !delivery.data ? (
        // Com dados em tela, uma atualização que falha não desmonta o formulário.
        <LoadError error={delivery.error} onRetry={() => void delivery.refetch()} />
      ) : (
        <Details delivery={delivery.data} />
      )}
    </div>
  )
}

function Details({ delivery }: { delivery: Delivery }) {
  const created = (useLocation().state as { created?: boolean } | null)?.created
  return (
    <>
      <div className="mt-2 flex flex-wrap items-center gap-3">
        <h1 className="font-mono text-2xl font-bold tracking-wider">{delivery.tracking_code}</h1>
        <StatusBadge status={delivery.status} />
      </div>
      <p className="mt-1 text-sm text-slate-600">
        Criada em {formatDateTime(delivery.created_at)} ·{' '}
        <Link to={`/rastreio/${delivery.tracking_code}`} className="text-brand-700 underline underline-offset-2">
          ver rastreio público
        </Link>
        {!delivery.anonymized_at && (
          <>
            {' · '}
            <Link
              to={`/transportadora/entregas/${delivery.id}/etiqueta`}
              className="text-brand-700 underline underline-offset-2"
            >
              imprimir etiqueta
            </Link>
          </>
        )}
      </p>
      {delivery.anonymized_at && (
        <div className="mt-4">
          <Alert tone="success">
            Os dados do destinatário foram apagados em {formatDateTime(delivery.anonymized_at)}, como manda a política
            de retenção. O histórico fica, mas a entrega não pode mais ser alterada.
          </Alert>
        </div>
      )}
      {created && (
        <div className="mt-4">
          <Alert tone="success">Entrega criada.</Alert>
        </div>
      )}

      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <section className="rounded-lg border border-slate-200 bg-white p-4">
          {!delivery.anonymized_at && (
            <>
              <h2 className="text-lg font-semibold">Mudar status</h2>
              <div className="mt-3">
                <StatusChange delivery={delivery} />
              </div>
            </>
          )}
          <h2 className={delivery.anonymized_at ? 'text-lg font-semibold' : 'mt-6 text-lg font-semibold'}>Histórico</h2>
          <History id={delivery.id} />
        </section>
        <section className="rounded-lg border border-slate-200 bg-white p-4">
          <h2 className="text-lg font-semibold">Dados da entrega</h2>
          <div className="mt-3">
            {delivery.anonymized_at ? (
              <p className="text-slate-600">Dados apagados.</p>
            ) : (
              <EditDelivery key={delivery.id} delivery={delivery} />
            )}
          </div>
        </section>
      </div>
    </>
  )
}

function StatusChange({ delivery }: { delivery: Delivery }) {
  const { api } = useAuth()
  const queryClient = useQueryClient()
  const change = useMutation({
    mutationFn: (input: { status: Status; note?: string }) => addEvent(api, delivery.id, input),
    onSettled: () => {
      // Também depois de um 409: alguém pode ter mudado o status antes.
      void queryClient.invalidateQueries({ queryKey: ['delivery', delivery.id] })
      void queryClient.invalidateQueries({ queryKey: ['events', delivery.id] })
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
    },
  })
  const conflict = change.error instanceof ApiError && change.error.status === 409
  return (
    <div className="flex flex-col gap-3">
      {change.isError && (
        <Alert>{conflict ? 'O status mudou enquanto você editava. Confira o histórico.' : errorMessage(change.error)}</Alert>
      )}
      <EventForm
        // Remonta quando o status muda, limpando o formulário.
        key={delivery.status}
        current={delivery.status}
        errors={fieldErrors(change.error)}
        sending={change.isPending}
        onSubmit={(input) => change.mutate(input)}
      />
    </div>
  )
}

function History({ id }: { id: number }) {
  const { api } = useAuth()
  const events = useQuery({ queryKey: ['events', id], queryFn: ({ signal }) => listEvents(api, id, signal) })
  if (events.isPending) return <Loading label="Carregando histórico" />
  if (events.isError) return <LoadError error={events.error} onRetry={() => void events.refetch()} />
  const list = [...events.data].reverse()
  return (
    <ol className="mt-3 flex flex-col gap-4">
      {list.map((ev) => (
        <li key={ev.id} className="flex gap-3">
          <span
            className={`flex size-8 shrink-0 items-center justify-center rounded-full ${toneClasses[statusInfo[ev.status].tone]}`}
          >
            <StatusIcon status={ev.status} className="size-4" />
          </span>
          <div>
            <p className="font-medium">{statusInfo[ev.status].label}</p>
            <p className="text-sm text-slate-600">{formatDateTime(ev.created_at)}</p>
            {ev.note && <p className="mt-1 text-sm whitespace-pre-line">{ev.note}</p>}
          </div>
        </li>
      ))}
    </ol>
  )
}

function EditDelivery({ delivery }: { delivery: Delivery }) {
  const { api } = useAuth()
  const queryClient = useQueryClient()
  const drivers = useDrivers()
  const [saved, setSaved] = useState(false)
  // A base da comparação é a dos valores com que o formulário foi montado, não
  // a mais recente: senão salvar desfaria o que outra pessoa mudou enquanto a
  // tela estava aberta. Ao salvar, o formulário remonta com a resposta.
  const [form, setForm] = useState({ delivery, version: 0 })
  const initial = inputOf(form.delivery)
  const save = useMutation({
    mutationFn: (input: DeliveryInput) => updateDelivery(api, delivery.id, changes(initial, input)),
    onMutate: () => setSaved(false),
    onSuccess: (d) => {
      queryClient.setQueryData(['delivery', d.id], d)
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
      setForm(({ version }) => ({ delivery: d, version: version + 1 }))
      setSaved(true)
    },
  })

  const errors = useMemo(() => fieldErrors(save.error), [save.error])

  if (drivers.isPending) return <Loading />
  if (!drivers.data) return <LoadError error={drivers.error} onRetry={() => void drivers.refetch()} />
  return (
    <DeliveryForm
      key={form.version}
      initial={initial}
      legacyAddress={form.delivery.postal_code ? undefined : form.delivery.address}
      drivers={drivers.data}
      errors={errors}
      notice={
        (saved && <Alert tone="success">Alterações salvas.</Alert>) ||
        (save.isError && <Alert>{errorMessage(save.error)}</Alert>)
      }
      sending={save.isPending}
      submitLabel="Salvar"
      onSubmit={(input) => save.mutate(input)}
    />
  )
}

function inputOf(d: Delivery): DeliveryInput {
  return {
    recipient_name: d.recipient_name,
    recipient_email: d.recipient_email,
    recipient_phone: d.recipient_phone,
    postal_code: d.postal_code,
    street: d.street,
    number: d.number,
    complement: d.complement,
    district: d.district,
    city: d.city,
    state: d.state,
    address_reference: d.address_reference,
    latitude: d.latitude,
    longitude: d.longitude,
    driver_id: d.driver_id ?? undefined,
  }
}

const addressKeys = [
  'postal_code',
  'street',
  'number',
  'complement',
  'district',
  'city',
  'state',
  'address_reference',
  'latitude',
  'longitude',
] as const

/**
 * Só o que mudou vai no PATCH: uma entrega antiga, sem o endereço em partes,
 * pode trocar de motorista sem preencher o endereço. Mudou algo do endereço,
 * vai o endereço inteiro com o pino, porque a API confere tudo junto e sem
 * coordenadas tira o pino antigo.
 */
function changes(before: DeliveryInput, after: DeliveryInput): Partial<DeliveryInput> {
  const out: Partial<DeliveryInput> = {}
  const keys = Object.keys(after) as (keyof DeliveryInput)[]
  for (const k of keys) {
    if (after[k] !== before[k]) Object.assign(out, { [k]: after[k] })
  }
  if (addressKeys.some((k) => k in out)) {
    for (const k of addressKeys) Object.assign(out, { [k]: after[k] })
  }
  return out
}
