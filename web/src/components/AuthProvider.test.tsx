import { act, configure, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useEffect } from 'react'
import { useNavigate, type NavigateFunction } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import { carrierSession, mockApi, renderApp } from '../test/render'

const delivery = (code: string) => ({
  id: 1,
  tracking_code: code,
  recipient_name: 'Maria Souza',
  address: 'Rua A, 10',
  status: 'pending',
  driver_id: null,
  created_at: '2026-10-01T10:00:00Z',
  updated_at: '2026-10-01T10:00:00Z',
})
const codeA = 'RSCONTAAAAAA'
const codeB = 'RSCONTABBBBB'

let navigate: NavigateFunction
/** Leva o teste a outra tela, como um link ou o botão voltar. */
function Navigation() {
  const go = useNavigate()
  useEffect(() => {
    navigate = go
  }, [go])
  return null
}

/** Duas contas; o cookie diz qual está logada (nenhuma, se null). */
function mockAccounts() {
  const server = { cookie: 'conta-a' as string | null }
  mockApi({
    'POST /auth/refresh': () => (server.cookie ? [200, { ...carrierSession, token: server.cookie }] : [401, {}]),
    'POST /auth/login': () => {
      server.cookie = 'conta-b'
      return [200, { ...carrierSession, token: server.cookie }]
    },
    'GET /deliveries': ({ headers }) => [
      200,
      [delivery(headers.get('Authorization') === 'Bearer conta-a' ? codeA : codeB)],
    ],
    'GET /drivers': () => [200, []],
  })
  return server
}

// O mesmo staleTime do main.tsx: sem limpeza, o dado antigo apareceria sem nova busca.
const open = () => renderApp('/transportadora/entregas', <Navigation />, { staleTime: 30_000 })

/** Vai ao rastreio, que não tem sessão, e deixa o provider desmontar. */
async function leave() {
  await act(async () => void navigate('/rastreio'))
}

describe('dados em memória ao sair das telas com sessão', () => {
  afterEach(() => configure({ reactStrictMode: false }))

  it('a sessão acaba fora do painel: a conta que entra depois não vê nada da anterior', async () => {
    const server = mockAccounts()
    open()
    expect(await screen.findByRole('link', { name: codeA })).toBeInTheDocument()
    await leave()
    server.cookie = null
    await act(async () => void navigate('/transportadora/entregas'))

    await userEvent.type(await screen.findByLabelText('E-mail'), 'outra@example.com')
    await userEvent.type(screen.getByLabelText('Senha'), 'senha-da-outra')
    await userEvent.click(screen.getByRole('button', { name: 'Entrar' }))
    await userEvent.click(await screen.findByRole('link', { name: 'Entregas' }))
    expect(await screen.findByRole('link', { name: codeB })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: codeA })).not.toBeInTheDocument()
  })

  it('outra conta entrou em outra aba: ao voltar, só aparecem os dados dela', async () => {
    const server = mockAccounts()
    open()
    expect(await screen.findByRole('link', { name: codeA })).toBeInTheDocument()
    await leave()
    server.cookie = 'conta-b'
    await act(async () => void navigate('/transportadora/entregas'))

    expect(await screen.findByRole('link', { name: codeB })).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: codeA })).not.toBeInTheDocument()
  })

  it('o StrictMode, que monta duas vezes, não prende a tela no carregamento', async () => {
    configure({ reactStrictMode: true })
    mockAccounts()
    open()
    expect(await screen.findByRole('link', { name: codeA })).toBeInTheDocument()
    await leave()
    await act(async () => void navigate('/transportadora/entregas'))
    expect(await screen.findByRole('link', { name: codeA })).toBeInTheDocument()
  })
})
