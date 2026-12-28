import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App } from './App'
import { ClientContext, newClient } from './api/client'
import './index.css'

const queries = new QueryClient({ defaultOptions: { queries: { staleTime: 5 * 60_000, retry: 1 } } })

createRoot(document.getElementById('root')!).render(
  <QueryClientProvider client={queries}>
    <ClientContext.Provider value={newClient()}>
      <App />
    </ClientContext.Provider>
  </QueryClientProvider>,
)
