import { act, screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { carrierSession, mockApi, renderApp } from '../../test/render'
import { FakeWebSocket } from '../../test/websocket'

const delivery = {
  id: 1,
  tracking_code: 'RS7K2M9QXA4P',
  recipient_name: 'Maria Souza',
  status: 'in_transit',
  driver_id: null,
  updated_at: '2026-10-01T15:00:00Z',
}
const summary = {
  since: '2026-09-02T00:00:00Z',
  by_status: { pending: 3, picked_up: 1, in_transit: 2, delivered: 10, failed: 1 },
  unassigned: 2,
}

/** Simula uma mudança avisada pelo WebSocket, que faz o painel buscar de novo. */
async function pushChange() {
  await waitFor(() => expect(FakeWebSocket.last('/live/deliveries')).toBeDefined())
  const ws = FakeWebSocket.last('/live/deliveries')!
  act(() => ws.open())
  act(() => ws.receive({ delivery_id: 1, status: 'delivered' }))
}

describe('atualização que falha no painel', () => {
  it.each([
    ['/transportadora/entregas', '/deliveries', 'RS7K2M9QXA4P'],
    ['/transportadora', '/summary', 'Em andamento'],
  ])('%s mantém o que já estava na tela', async (page, path, text) => {
    let fail = false
    const calls = mockApi({
      'POST /auth/refresh': () => [200, carrierSession],
      'GET /drivers': () => [200, []],
      'GET /deliveries': () => (fail ? [503, { error: 'unavailable' }] : [200, [delivery]]),
      'GET /summary': () => (fail ? [503, { error: 'unavailable' }] : [200, summary]),
    })
    renderApp(page)
    expect(await screen.findByText(text)).toBeInTheDocument()

    fail = true
    const count = () => calls.filter((c) => c.path.split('?')[0] === path).length
    const before = count()
    await pushChange()
    await waitFor(() => expect(count()).toBeGreaterThan(before))
    // Dá tempo de a resposta com erro chegar à tela.
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)))
    expect(screen.getByText(text)).toBeInTheDocument()
    expect(screen.queryByText('Não foi possível carregar')).not.toBeInTheDocument()
  })
})
