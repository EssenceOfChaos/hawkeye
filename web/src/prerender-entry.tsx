import { StrictMode } from 'react'
import { prerenderToNodeStream } from 'react-dom/static'
import { StaticRouter } from 'react-router'
import { AppRoutes } from './App.tsx'
import { AuthProvider } from './AuthProvider'

// Build only (build/prerender-plugin.ts): renders a public page to HTML as a signed-out visitor first sees it, so readers that don't run
// JavaScript (AI assistants' crawlers, link previews, Google before it renders) get the page's real content instead of an empty <div>.
// Effects don't run here, so nothing is fetched: the sections that load from the API (the pricing cards) show their loading state.
// prerenderToNodeStream waits for lazy pages (About, cron job monitoring, Elixir) instead of writing their loading spinner.

export async function renderPublicPage(path: string): Promise<string> {
  const { prelude } = await prerenderToNodeStream(
    <StrictMode>
      <StaticRouter location={path}>
        <AuthProvider>
          <AppRoutes />
        </AuthProvider>
      </StaticRouter>
    </StrictMode>,
  )
  const decoder = new TextDecoder()
  let html = ''
  for await (const chunk of prelude as AsyncIterable<string | Uint8Array>) html += typeof chunk === 'string' ? chunk : decoder.decode(chunk, { stream: true })
  return html + decoder.decode()
}
