import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { Alert } from '../../components/Alert'
import { DeliveryForm } from '../../components/DeliveryForm'
import { LoadError, Loading } from '../../components/States'
import { ApiError, errorMessage } from '../../lib/api'
import { useAuth } from '../../lib/auth'
import { createDelivery, type DeliveryInput } from '../../lib/deliveries'
import { fieldErrors } from '../../lib/fields'
import { useDrivers } from '../../lib/queries'

export function NewDeliveryPage() {
  const { api } = useAuth()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const drivers = useDrivers()
  // Uma chave por formulário: reenviar depois de uma falha de rede ou de um 5xx
  // (um 502 do proxy não diz se a entrega foi criada) não cria outra entrega.
  // Num 4xx nada foi criado e os dados vão mudar, então a chave é trocada.
  const [key, setKey] = useState(() => crypto.randomUUID())

  const create = useMutation({
    mutationFn: (input: DeliveryInput) => createDelivery(api, input, key),
    onSuccess: (d) => {
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
      navigate(`/transportadora/entregas/${d.id}`, { state: { created: true } })
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status >= 400 && err.status < 500) setKey(crypto.randomUUID())
    },
  })
  const errors = useMemo(() => fieldErrors(create.error), [create.error])
  // A chave mantida já tinha criado uma entrega, com outros dados.
  const keyUsed = create.error instanceof ApiError && 'idempotency_key' in create.error.fields

  return (
    <div className="max-w-2xl">
      <Link to="/transportadora/entregas" className="text-sm font-medium text-brand-700 hover:underline">
        ← Entregas
      </Link>
      <h1 className="mt-2 text-2xl font-bold">Nova entrega</h1>
      <div className="mt-6 flex flex-col gap-4">
        {drivers.isPending ? (
          <Loading />
        ) : !drivers.data ? (
          <LoadError error={drivers.error} onRetry={() => void drivers.refetch()} />
        ) : (
          <DeliveryForm
            drivers={drivers.data}
            errors={errors}
            notice={
              create.isError && (
                <Alert>
                  {keyUsed
                    ? 'Uma tentativa anterior pode já ter criado a entrega. Confira a lista de entregas antes de enviar de novo.'
                    : errorMessage(create.error)}
                </Alert>
              )
            }
            sending={create.isPending}
            submitLabel="Criar entrega"
            onSubmit={(input) => create.mutate(input)}
          />
        )}
      </div>
    </div>
  )
}
