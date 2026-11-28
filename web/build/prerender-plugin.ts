import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { build, type Plugin } from 'vite'
import { STATIC_PAGES } from '../src/seo.ts'
import { pageFile, renderPage, renderSitemap } from './render.ts'

/** Where the server build of src/prerender-entry.tsx goes: inside the project, so its imports (react, react-router) resolve. Removed after use. */
const SSR_DIR = 'node_modules/.cache/hawkeye-prerender'

/**
 * After the build, writes one HTML file per page with fixed address (dist/pages/<name>.html) from the built index.html, and
 * dist/sitemap.xml. An indexable page's file carries the page itself, rendered by React at build time (src/prerender-entry.tsx), so readers
 * that don't run JavaScript see its content. The web server (deploy/Caddyfile) serves a page's file when it exists and the plain index.html
 * otherwise (signed-in pages with ids, status pages, 404s). index.html itself is left as it is: it must stay neutral, because it is the
 * fallback for those.
 */
export function prerender(): Plugin {
  let root = process.cwd()
  return {
    name: 'hawkeye-prerender',
    // Not in the server build this plugin starts itself.
    apply: (config, env) => env.command === 'build' && !config.build?.ssr,
    configResolved(config) {
      root = config.root
    },
    async writeBundle(options) {
      const dir = options.dir
      if (!dir) return
      const ssrDir = join(root, SSR_DIR)
      try {
        const render = await loadRenderer(root, ssrDir)
        const shell = readFileSync(join(dir, 'index.html'), 'utf8')
        for (const page of STATIC_PAGES) {
          const body = page.index ? await render(page.path) : undefined
          if (body !== undefined) checkContent(page.path, body, dir)
          const file = join(dir, pageFile(page.path))
          mkdirSync(dirname(file), { recursive: true })
          writeFileSync(file, renderPage(shell, page, body))
        }
      } finally {
        // After rendering, not before: the lazy pages (About, Elixir) load their chunks from here as they render.
        rmSync(ssrDir, { recursive: true, force: true })
      }
      writeFileSync(join(dir, 'sitemap.xml'), renderSitemap())
    },
  }
}

/** Builds src/prerender-entry.tsx for Node with the same config (so asset addresses match the app's build) and loads it. */
async function loadRenderer(root: string, outDir: string): Promise<(path: string) => Promise<string>> {
  await build({
    root,
    logLevel: 'warn',
    build: { ssr: 'src/prerender-entry.tsx', outDir, emptyOutDir: true, copyPublicDir: false },
  })
  const entry = (await import(pathToFileURL(join(outDir, 'prerender-entry.js')).href)) as { renderPublicPage: (path: string) => Promise<string> }
  return entry.renderPublicPage
}

/** Stops the build when a rendered page would mislead a reader: no heading, a picture the app's build doesn't have, or (home) no legal links. */
function checkContent(path: string, body: string, dir: string) {
  if (!/<h1[\s>]/.test(body)) throw new Error(`prerender: ${path} rendered without an <h1>`)
  for (const [, asset] of body.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)) {
    if (!existsSync(join(dir, asset))) throw new Error(`prerender: ${path} refers to ${asset}, which the build did not write`)
  }
  // Google's app verification (sign in with Google) reads the home page for links to the Privacy Policy and Terms.
  if (path === '/' && !(body.includes('href="/privacy"') && body.includes('href="/terms"'))) throw new Error('prerender: the home page has no Privacy Policy or Terms link')
}
