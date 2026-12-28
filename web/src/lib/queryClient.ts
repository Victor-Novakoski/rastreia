import { QueryClient, type DefaultOptions } from '@tanstack/react-query'

/**
 * O QueryClient da aplicação; os testes usam o mesmo e só trocam o que
 * precisam em queries. networkMode 'always': sem sinal, o padrão pausa a
 * chamada em silêncio; assim ela falha na hora e a tela avisa.
 */
export function createQueryClient(queries?: DefaultOptions['queries']) {
  return new QueryClient({
    defaultOptions: {
      queries: { staleTime: 30_000, retry: 1, refetchOnWindowFocus: false, networkMode: 'always', ...queries },
      mutations: { networkMode: 'always' },
    },
  })
}
