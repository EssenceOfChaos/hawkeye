# Web app and public site

Read with the root `CLAUDE.md` (spelling, "Every feature also updates").

## Copy

- Card paragraph text (landing steps, feature cards, audience blurbs) is one or two short sentences, about 10 to 20 words. Details belong in
  the FAQ, the docs or the feature's own page. Draft the short version first and cut any sentence that only adds detail.

## Motion on public pages

- Every new public marketing page (product pages, comparison pages, hubs) gets the motion set from `src/motion.ts`: the rotating scrambled
  hero line (`rotateScramble`, with an sr-only sentence beside it), parallax hero art (`parallax`), and `Reveal` (`src/components/Reveal.tsx`)
  on sections, tables and cards. Comparison pages get it through `useHeroMotion(PHRASES)` in `src/pages/compare/compare.ts`.
- Never leave the phrases empty, and check in a browser with motion on that it animates.
- Reduced motion: `useHeroMotion` and `Reveal` skip it themselves. If you call `rotateScramble` or `parallax` directly, guard with
  `prefersReducedMotion()` and run them inside `inScope`, as `src/pages/LandingPage.tsx` does. `Reveal` animates only children marked
  `data-reveal`.

## Tests that keep copy in sync

- `src/pages/PlanCardsInSync.test.tsx`: pricing cards match the plans and each other.
- `src/seo.test.ts` and `src/prerender.test.ts`: every public route has its SEO entry, and the prerendered HTML has the right title, canonical
  and robots tags.
- `src/pages/LandingPage.test.tsx` and `src/pages/MonitoringLandingPage.test.tsx`: the landing pages' cards, icons and FAQ.
- `src/pages/docs/DocsPages.test.tsx`: the docs index and articles.

## A new public page

It needs a route in `src/App.tsx`, an entry in `src/seo.ts`, and its path in the `@app` regex in `deploy/Caddyfile`. Without the Caddy path
it works in development and returns 404 in production. A staff-only or unlisted page still gets its `seo.ts` entry, with `index: false`: that makes it `noindex` (`src/usePageMeta.ts`), and
`src/seo.test.ts` fails for a route without an entry.

## daisyUI components

- Tailwind's reset isn't loaded (`src/daisy.css`), so a daisyUI component that relies on it needs the missing bits in `index.css` (the OTP input
  needs `font: inherit`), and broad page rules (`main.auth input`, `main.auth label`) must exclude it or be outranked. Check it in a browser on
  each page it appears: `src/components/CodeInput.tsx` looked right on the account page and broken on the sign-in page.

## Toggles

- A link or button that opens a panel shows that it's open: use the `button.disclosure` chevron (`DetailsToggle` in
  `src/pages/IncidentsPage.tsx`), which turns over with `aria-expanded`. A long panel also gets a close button at its end. "What HawkEye saw"
  had neither, and people couldn't tell how to close it.

## Phone width

- A grid that can hold code or other long unbroken text needs `grid-template-columns: minmax(0, 1fr)`: the default column grows to the longest
  line and the whole page scrolls sideways. Check at 390 px with every panel open, not only as the page first loads.
