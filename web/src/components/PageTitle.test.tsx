import { render } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { PageTitle } from './PageTitle'

describe('PageTitle', () => {
  it.each([
    ['/', 'Rastreia: rastreio de entregas em tempo real'],
    ['/rastreio/rs7k2m9qxa4p', 'Rastreio RS7K2M9QXA4P · Rastreia'],
    ['/rastreio/abc', 'Rastreio · Rastreia'],
    ['/transportadora/entregas', 'Entregas · Rastreia'],
    ['/transportadora/entregas/nova', 'Nova entrega · Rastreia'],
    ['/transportadora/entregas/1', 'Entrega · Rastreia'],
    ['/motorista/rota', 'Rota de hoje · Rastreia'],
    ['/nada/aqui', 'Página não encontrada · Rastreia'],
  ])('%s vira "%s"', (path, title) => {
    render(
      <MemoryRouter initialEntries={[path]}>
        <PageTitle />
      </MemoryRouter>,
    )
    expect(document.title).toBe(title)
  })
})
