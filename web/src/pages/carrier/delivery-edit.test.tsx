import { act, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { carrierSession, mockApi, renderApp } from '../../test/render'
import { FakeWebSocket } from '../../test/websocket'

const delivery = {
  id: 1,
  tracking_code: 'RS7K2M9QXA4P',
  recipient_name: 'Maria Souza',
  recipient_email: 'maria@example.com',
  recipient_phone: '11987654321',
  address: 'Praça da Sé, 10',
  postal_code: '01001000',
  street: 'Praça da Sé',
  number: '10',
  complement: '',
  district: 'Sé',
  city: 'São Paulo',
  state: 'SP',
  address_reference: '',
  latitude: null,
  longitude: null,
  status: 'pending',
  driver_id: 2,
  created_at: '2026-10-01T10:00:00Z',
  updated_at: '2026-10-01T15:00:00Z',
  completed_at: null,
  anonymized_at: null,
}
const driver = { id: 2, name: 'João', email: 'joao@example.com', role: 'driver', created_at: '2026-10-01T09:00:00Z' }
const drivers = [driver, { ...driver, id: 3, name: 'Rita' }]

/** A entrega como está no servidor, que o teste muda no papel de outra pessoa. */
function mockDelivery(patch?: (body: object) => [number, unknown?]) {
  const server = { delivery: { ...delivery }, failing: false }
  const calls = mockApi({
    'POST /auth/refresh': () => [200, carrierSession],
    'GET /drivers': () => (server.failing ? [500, {}] : [200, drivers]),
    'GET /deliveries/1': () => (server.failing ? [500, {}] : [200, server.delivery]),
    'GET /deliveries/1/events': () => [200, []],
    'PATCH /deliveries/1': ({ body }) => {
      if (patch) return patch(body as object)
      server.delivery = { ...server.delivery, ...(body as object) }
      return [200, server.delivery]
    },
  })
  const patches = () => calls.filter((c) => c.method === 'PATCH').map((c) => c.body)
  const reads = (path: string) => calls.filter((c) => c.method === 'GET' && c.path === path).length
  return { server, patches, reads }
}

async function liveChange() {
  const ws = await waitFor(() => FakeWebSocket.last('/live/deliveries')!)
  await act(async () => ws.receive({ delivery_id: 1 }))
}

const save = () => userEvent.click(screen.getByRole('button', { name: 'Salvar' }))

async function retype(label: string, value: string) {
  await userEvent.clear(screen.getByLabelText(label))
  await userEvent.type(screen.getByLabelText(label), value)
}

describe('edição de entrega', () => {
  it('salvar não desfaz o que outra pessoa mudou nem apaga o que está sendo digitado', async () => {
    const { server, patches, reads } = mockDelivery()
    renderApp('/transportadora/entregas/1')
    await screen.findByRole('option', { name: 'Rita' })
    await retype('Nome', 'Maria Silva')

    server.delivery = { ...server.delivery, driver_id: 3 }
    await liveChange()
    await waitFor(() => expect(reads('/deliveries/1')).toBe(2))
    expect(screen.getByLabelText('Nome')).toHaveValue('Maria Silva')

    await save()
    expect(await screen.findByText('Alterações salvas.')).toBeInTheDocument()
    expect(patches()).toEqual([{ recipient_name: 'Maria Silva' }])
    // Depois de salvar, o formulário mostra o que a API devolveu.
    expect(screen.getByLabelText('Motorista')).toHaveValue('3')
  })

  it('a base passa a ser a resposta: o segundo envio manda só o que mudou depois', async () => {
    const { patches } = mockDelivery((body) => [200, { ...delivery, ...body, recipient_name: 'Maria Silva' }])
    renderApp('/transportadora/entregas/1')
    await screen.findByRole('option', { name: 'Rita' })
    await retype('Nome', 'maria silva')
    await save()
    expect(await screen.findByText('Alterações salvas.')).toBeInTheDocument()
    expect(screen.getByLabelText('Nome')).toHaveValue('Maria Silva')

    await userEvent.selectOptions(screen.getByLabelText('Motorista'), 'Rita')
    await save()
    await waitFor(() => expect(patches()).toHaveLength(2))
    expect(patches()[1]).toEqual({ driver_id: 3 })
  })

  it('atualização que falha não desmonta o formulário', async () => {
    const { server, reads } = mockDelivery()
    renderApp('/transportadora/entregas/1')
    await screen.findByRole('option', { name: 'Rita' })
    await retype('Nome', 'Maria Silva')

    // A conexão cai e volta: tudo é recarregado, e a API falha.
    const ws = await waitFor(() => FakeWebSocket.last('/live/deliveries')!)
    await act(async () => {
      ws.open()
      ws.drop()
    })
    await waitFor(() => expect(FakeWebSocket.last('/live/deliveries')).not.toBe(ws), { timeout: 3000 })
    server.failing = true
    await act(async () => FakeWebSocket.last('/live/deliveries')!.open())
    await waitFor(() => expect(reads('/drivers')).toBe(2))
    await waitFor(() => expect(reads('/deliveries/1')).toBe(2))
    await act(() => new Promise((resolve) => setTimeout(resolve, 20)))

    expect(screen.getByLabelText('Nome')).toHaveValue('Maria Silva')
    expect(screen.queryByRole('button', { name: 'Tentar de novo' })).not.toBeInTheDocument()
  })

  it('no 422, o aviso fica junto do botão e o foco vai ao primeiro campo com erro', async () => {
    mockDelivery(() => [422, { error: 'invalid input', fields: { recipient_email: 'must be a valid e-mail' } }])
    renderApp('/transportadora/entregas/1')
    await screen.findByRole('option', { name: 'Rita' })
    await retype('Nome', 'Maria Silva')
    await save()

    const alert = await screen.findByText('Confira os campos destacados.')
    expect(screen.getByRole('button', { name: 'Salvar' }).closest('form')).toContainElement(alert)
    await waitFor(() => expect(screen.getByLabelText('E-mail')).toHaveFocus())
    expect(screen.getByLabelText('Nome')).toHaveValue('Maria Silva')
  })
})

describe('nova entrega', () => {
  async function fill() {
    await userEvent.type(await screen.findByLabelText('Nome'), 'Maria')
    await userEvent.type(screen.getByLabelText('Telefone'), '11987654321')
    await userEvent.type(screen.getByLabelText('E-mail'), 'maria@example.com')
    await userEvent.type(screen.getByLabelText('CEP'), '01001000')
    await userEvent.type(screen.getByLabelText('Rua'), 'Praça da Sé')
    await userEvent.type(screen.getByLabelText('Número'), '10')
    await userEvent.type(screen.getByLabelText('Bairro'), 'Sé')
    await userEvent.type(screen.getByLabelText('Cidade'), 'São Paulo')
    await userEvent.selectOptions(screen.getByLabelText('UF'), 'SP')
  }

  function mockCreate(answers: [number, unknown?][]) {
    const calls = mockApi({
      'POST /auth/refresh': () => [200, carrierSession],
      'GET /drivers': () => [200, drivers],
      'GET /ws/01001000/json/': () => [200, { localidade: 'São Paulo', uf: 'SP' }],
      'POST /deliveries': () => answers.shift()!,
    })
    return () => calls.filter((c) => c.method === 'POST' && c.path === '/deliveries').map((c) => c.headers.get('Idempotency-Key'))
  }

  const create = () => userEvent.click(screen.getByRole('button', { name: 'Criar entrega' }))

  it('mantém a chave de idempotência num 5xx e troca num 4xx', async () => {
    const keys = mockCreate([
      [502, {}],
      [422, { error: 'invalid input', fields: { idempotency_key: 'was already used with a different request' } }],
      [503, {}],
    ])
    renderApp('/transportadora/entregas/nova')
    await fill()
    await create()
    expect(await screen.findByText('Algo deu errado do nosso lado.')).toBeInTheDocument()
    await create()
    expect(await screen.findByText(/Uma tentativa anterior pode já ter criado a entrega/)).toBeInTheDocument()
    await create()
    await waitFor(() => expect(keys()).toHaveLength(3))
    expect(keys()[1]).toBe(keys()[0])
    expect(keys()[2]).not.toBe(keys()[1])
  })

  it('no 422, o aviso fica junto do botão e o foco vai ao primeiro campo com erro', async () => {
    mockCreate([[422, { error: 'invalid input', fields: { street: 'is required', city: 'is required' } }]])
    renderApp('/transportadora/entregas/nova')
    await fill()
    await create()

    const alert = await screen.findByText('Confira os campos destacados.')
    expect(screen.getByRole('button', { name: 'Criar entrega' }).closest('form')).toContainElement(alert)
    await waitFor(() => expect(screen.getByLabelText('Rua')).toHaveFocus())
  })
})
