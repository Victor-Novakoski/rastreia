import { useEffect } from 'react'
import { matchPath, useLocation } from 'react-router'
import { isValidCode, normalizeCode } from '../lib/tracking'

const home = 'Rastreia: rastreio de entregas em tempo real'

// Na ordem de busca: "nova" vem antes de ":id".
const titles: [string, string][] = [
  ['/rastreio', 'Rastrear entrega'],
  ['/transportadora/entrar', 'Entrar no painel'],
  ['/transportadora/cadastro', 'Criar conta'],
  ['/transportadora', 'Visão geral'],
  ['/transportadora/entregas', 'Entregas'],
  ['/transportadora/entregas/nova', 'Nova entrega'],
  ['/transportadora/entregas/:id', 'Entrega'],
  ['/transportadora/entregas/:id/etiqueta', 'Etiqueta'],
  ['/transportadora/motoristas', 'Motoristas'],
  ['/motorista/entrar', 'Entrar no app'],
  ['/motorista', 'Entregas'],
  ['/motorista/rota', 'Rota de hoje'],
  ['/motorista/entregas/:id', 'Entrega'],
]

/** O título da aba acompanha a rota, para o histórico e os favoritos dizerem qual tela é. */
export function PageTitle() {
  const { pathname } = useLocation()
  useEffect(() => {
    document.title = titleFor(pathname)
  }, [pathname])
  return null
}

function titleFor(pathname: string): string {
  // Os redirecionamentos para a página inicial usam o título dela.
  if (pathname === '/' || matchPath('/entrar', pathname)) return home
  const tracking = matchPath('/rastreio/:code', pathname)
  if (tracking) {
    const code = normalizeCode(tracking.params.code ?? '')
    return `${isValidCode(code) ? `Rastreio ${code}` : 'Rastreio'} · Rastreia`
  }
  const found = titles.find(([path]) => matchPath(path, pathname))
  return `${found?.[1] ?? 'Página não encontrada'} · Rastreia`
}
