import { useQueryClient } from '@tanstack/react-query'
import { NavLink, Outlet } from 'react-router'
import { useAuth } from '../lib/auth'
import { useMe } from '../lib/me'
import type { PanelChange } from '../lib/deliveries'
import { useLive } from '../lib/useLive'
import { logoutFailed, useLogout } from '../lib/useLogout'
import { Alert } from './Alert'
import { LiveBadge } from './LiveBadge'
import { Logo } from './Logo'

const link = ({ isActive }: { isActive: boolean }) =>
  `inline-flex min-h-11 items-center rounded-md px-2 font-medium sm:px-3 focus-visible:outline-2 focus-visible:outline-white ${isActive ? 'bg-brand-700' : 'hover:bg-brand-700/60'}`

export function CarrierLayout() {
  const { exit, busy, failed } = useLogout()
  const live = usePanelLive()
  const me = useMe()
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="bg-brand-800 text-white">
        <nav className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-2 gap-y-1 px-4 py-2" aria-label="Painel da transportadora">
          <span className="flex min-w-0 flex-1 items-center gap-2 sm:mr-4 sm:max-w-60 sm:flex-none">
            <Logo className="size-7 shrink-0" />
            <span className="flex min-w-0 flex-col leading-tight">
              <span className="font-bold">Rastreia</span>
              {me.data && <span className="truncate text-sm text-brand-50/80">{me.data.carrier.name}</span>}
            </span>
          </span>
          {/* No celular as seções descem para a segunda linha; "ao vivo" e Sair ficam na primeira. */}
          <div className="order-last flex w-full flex-wrap gap-1 sm:order-none sm:w-auto sm:gap-2">
            <NavLink to="/transportadora" end className={link}>
              Visão geral
            </NavLink>
            <NavLink to="/transportadora/entregas" className={link}>
              Entregas
            </NavLink>
            <NavLink to="/transportadora/motoristas" className={link}>
              Motoristas
            </NavLink>
          </div>
          <span className="sm:ml-auto">{live && <LiveBadge tone="dark" />}</span>
          <button
            type="button"
            onClick={exit}
            disabled={busy}
            className="min-h-11 min-w-11 rounded-md px-3 font-medium hover:bg-brand-700/60 disabled:opacity-60"
          >
            Sair
          </button>
        </nav>
      </header>
      <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-6">
        {failed && (
          <div className="mb-4">
            <Alert>{logoutFailed}</Alert>
          </div>
        )}
        <Outlet />
      </main>
    </div>
  )
}

/** Recarrega listas e detalhes quando outra pessoa muda uma entrega. */
function usePanelLive(): boolean {
  const { accessToken } = useAuth()
  const queryClient = useQueryClient()
  return useLive('/live/deliveries', {
    token: accessToken,
    onMessage: (data) => {
      const { delivery_id: id } = data as PanelChange
      void queryClient.invalidateQueries({ queryKey: ['deliveries'] })
      void queryClient.invalidateQueries({ queryKey: ['delivery', id] })
      void queryClient.invalidateQueries({ queryKey: ['events', id] })
    },
    // Durante a queda alguma mudança pode ter passado sem aviso.
    onOpen: (again) => {
      if (again) void queryClient.invalidateQueries()
    },
  })
}
