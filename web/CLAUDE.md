# Web app and public site

Read with the root `CLAUDE.md` (spelling, "Every feature also updates").

## Copy

- Card paragraph text (landing steps, feature cards, audience blurbs) is one or two short sentences, about 10 to 20 words. Details belong in
  the FAQ, the docs or the feature's own page. Draft the short version first and cut any sentence that only adds detail.
- The home page has six feature cards and ten FAQ questions, and stays there (`src/pages/LandingPage.test.tsx` checks). A new feature is a line in one of
  the six groups (four lines at most); a new question replaces one. Anything cut must still be answered in the docs.
- Each home page feature card ends with one link to the page that says more, and an FAQ answer is paragraphs of at most 50 words (a `\n` in the text starts one).

## Motion on public pages

- Every new public marketing page (product pages, comparison pages, hubs) gets the motion set from `src/motion.ts`: the rotating scrambled
  hero line (`rotateScramble`, with an sr-only sentence beside it), parallax hero art (`parallax`), and `Reveal` (`src/components/Reveal.tsx`)
  on sections, tables and cards. Comparison pages get it through `useHeroMotion(PHRASES)` in `src/pages/compare/compare.ts`.
- The home page's hero (`src/components/LandingHero.tsx`) is the exception: the owner chose to drop the rotating line there. It keeps the parallax, on
  the sample incident.
- `/monitoring` (`src/pages/MonitoringLandingPage.tsx`), where ads lead, is a second exception: one message, so no rotating line, and no links that lead off the page
  except sign in, sign up and the footer. It keeps the parallax.
- Free tools (`src/components/ToolShell.tsx`) are the third exception: people come for an answer, so there is no rotating line and nothing fades in on scroll.
  Motion goes on the result (`Appear`, `pop`), about half a second at most. Scout is on the sign-up card (`ToolCta`), never beside a result. A tool with a
  report passes `form` and `result`: they stand side by side, and a labeled sample fills the result's place until a check starts. Build it with `src/components/ToolResult.tsx`, and draw the
  sample with the report's own code, without headings.
- The blog's scene comes into focus once it has loaded (`focusIn`). Start such an entrance on the image's `load`, not on mount, or a slow connection misses it.
- Never leave the phrases empty, and check in a browser with motion on that it animates.
- Reduced motion: `useHeroMotion` and `Reveal` skip it themselves. If you call `rotateScramble` or `parallax` directly, guard with
  `prefersReducedMotion()` and run them inside `inScope`, as `src/pages/CronMonitoringPage.tsx` does. `Reveal` animates only children marked
  `data-reveal`.
- A list that re-sorts itself while people look at it uses `src/components/ReorderList.tsx`, so they see what moved. Look at frames from the middle of the
  move, not just the ends: see-through lines and padding outside the measured size both looked wrong only on the way.
- Load a script the page can do without through `loadOptional` (`src/chunkReload.ts`): a plain `import()` that fails after a deploy reloads the page.

## Pricing

- `/pricing` (`src/pages/PricingPage.tsx`) has the full table, what the free plan includes and what other tools cost. The home page keeps the cards and links
  there. Hardly anyone searches for "website monitoring pricing", so its headings answer what people do search for: free website monitoring and
  status page pricing. Its billing answers follow the Terms and `docs/billing.md`; its competitor prices come from `seo.ts`.
- The cards (`src/components/PlanDetails.tsx`) and the table (`src/components/PlanComparison.tsx`) are shared by the pricing, home, monitoring and billing pages.
  A page passes its button as `action`, which sits right under the price. A line's words vary in length: check at 1024 and 1440 px, monthly and yearly,
  that the buttons stay in a row, and look at the billing page too, where the cards are narrower.

## Comparison pages

- A comparison table's marks (included, costs more, not there) come from the cell's words (`marks` in `src/pages/compare/compare.ts`). Reword a cell and
  check its mark is still fair to the competitor: credits a plan includes aren't an extra cost, and "not listed" is a dash, never a cross.

## Tests that keep copy in sync

- `src/pages/PlanCardsInSync.test.tsx`: pricing cards match the plans and each other.
- `src/seo.test.ts` and `src/prerender.test.ts`: every public route has its SEO entry, and the prerendered HTML has the right title, canonical
  and robots tags.
- `src/pages/LandingPage.test.tsx` and `src/pages/MonitoringLandingPage.test.tsx`: the landing pages' cards, icons and FAQ.
- `src/pages/docs/DocsPages.test.tsx`: the docs index and articles. `searchDocs.test.ts` beside it: what common searches find.

## Docs articles

- The docs search (`src/pages/docs/searchDocs.ts`) reads the articles by calling them: keep an article a plain function without hooks, and give every
  `h2` and `h3` an `id`, which is where a result leads. A new article needs a `group`, the menu heading it is listed under. Use the words people
  search for at least once (SSL, 2FA), and write `{' '}` where a line ends next to a tag: JSX drops that space.
- Keep a paragraph or list item under 100 words (`DocsPages.test.tsx` checks): split it, or make it a list. A note that costs people if they miss it goes
  in `src/components/Callout.tsx`, at most one or two an article. The "On this page" list is made from the headings with an `id`.
- The same example in several languages goes in `src/components/CodeTabs.tsx`. Run every one against real input before publishing it (the webhook
  checks were run against a request HawkEye's code built), and if a shown example is reformatted to read, say so: the webhook body arrives on one line.
- The n8n workflows in `public/n8n/` carry the guide's signature check (`N8N_CHECK`, `src/n8nTemplates.test.ts`), with the secret in a Crypto credential and no Code node. Change one by importing it into a
  current n8n and running it, not by editing the JSON blind: the import menu and node options changed between n8n versions. Their notes follow n8n's
  template-library rules (a yellow overview with "How it works" and "Setup", white notes over each group of nodes), which the same test checks.

## The public header

- Home, docs, blog, compare, contact, about, legal, cron job monitoring, Elixir and the free tools share `src/components/SiteHeader.tsx`. A new link goes there once; check that the row still fits just above
  860 px, where the links move behind the Menu button.

## Legal pages

- The wording of `src/pages/LegalPages.tsx` is counsel's. A design change leaves every word alone: compare the pages' text before and after. A new heading needs an
  `id` without its number, and a mention of another section links to it (`LegalPages.test.tsx` checks both).

## Footers

- Smaller public pages (contact, tools, docs, legal) and the signed-in app end with `src/components/PageFooter.tsx`, placed after the page's content
  container, not inside it, so it is centered and sits at the bottom. Marketing pages use `SiteFooter`.

## Width of public pages

- Sections share `--page` (the widest they get) and `--gutter` (the space kept from the edge of the screen), set at the top of `src/index.css`. Use them
  instead of a new `max-width`, keep paragraphs to about 48rem, and look at 1440 and 1920 px as well as a phone.

## A new public page

It needs a route in `src/App.tsx`, an entry in `src/seo.ts`, and its path in the `@app` regex in `deploy/Caddyfile`. Without the Caddy path
it works in development and returns 404 in production. A staff-only or unlisted page still gets its `seo.ts` entry, with `index: false`: that makes it `noindex` (`src/usePageMeta.ts`), and
`src/seo.test.ts` fails for a route without an entry.
The prerender runs no effects, so an indexed page renders its content from data built into the site on the first render (`src/plans.json`,
`src/contactCategories.json`, each kept equal to the server by a Go test) and fetches only to refresh it: a loading state there is what crawlers read.
Public pages pick signed-in wording ("Open dashboard") with `useSignedIn()` from `src/auth.ts`, not `status === 'authenticated'`, which flashed
"Sign in" on every refresh; anything that grants access still waits for `status`.
An indexed page that loads something from the API needs an `Allow` line for it in `public/robots.txt`: Google renders the page without what is blocked, and
the contact form's error message got it reported as a soft 404.

## The blog

- Posts are listed in `src/blogPosts.ts` (its top comment says what else publishing one needs) with their words in `src/pages/blog/postBodies.tsx` (and `posts.ts` beside it).
- Tags come from the short list in `src/blogPosts.ts` (`POST_TAGS`) and filter `/blog` (`?tag=`). Reuse one before adding another; a test fails on a tag no post has.
- Drafts live in `blog-drafts/` at the root, which git ignores: the repository is public, so never commit an unpublished post or put its text in the app.
- Try a post's commands before publishing them. A draft said `crontab` refuses hour 30; Debian 12 saves it without an error (found 2026-12-28).

## daisyUI components

- Tailwind's reset isn't loaded (`src/daisy.css`), so a daisyUI component that relies on it needs the missing bits in `index.css` (the OTP input
  needs `font: inherit`), and broad page rules (`main.auth input`, `main.auth label`) must exclude it or be outranked. Check it in a browser on
  each page it appears: `src/components/CodeInput.tsx` looked right on the account page and broken on the sign-in page.
- `RequireAuthStandalone` already wraps its pages in `<main className="auth">`; the signed-out routes add their own.
- A page opened from an emailed link by someone signed out asks before it acts: mail scanners open every link.
- `main.auth` hides its overflow, so a card wider than a phone is cut off without any sideways scrolling. Measure the card's right edge at 320 px,
  not the page's scroll width (found 2026-12-28).

## Shared form parts

- A component used on both the monitor form and a multi-step step (`src/components/GraphQLFields.tsx`) sits inside the step's `fieldset.group`,
  whose `legend` rule (bold, padded) reaches its own fieldsets: give the part's legend a `fieldset.<name> legend` rule, and look at it in a step too.

## Toggles

- A link or button that opens a panel shows that it's open: use the `button.disclosure` chevron (`DetailsToggle` in
  `src/pages/IncidentsPage.tsx`), which turns over with `aria-expanded`. A long panel also gets a close button at its end. "What HawkEye saw"
  had neither, and people couldn't tell how to close it.

## Phone width

- A grid that can hold code or other long unbroken text needs `grid-template-columns: minmax(0, 1fr)`: the default column grows to the longest
  line and the whole page scrolls sideways. Check at 390 px with every panel open, not only as the page first loads.
- The same goes for a `<select>`: its longest option sets its width, which cut the card off on `/connect` until `main.auth` got that column.
- In `repeat(auto-fit, minmax(20rem, 1fr))` write the minimum as `min(20rem, 100%)`, or the column is wider than a 320 px screen.
- A table on a signed-in page uses `StackedTable` (`src/components/StackedTable.tsx`), which turns each row into a labeled card on phones. A
  plain `.table-wrap` hides columns off-screen, and people don't scroll sideways to find them.
- A page that needs every monitor uses `allMonitors` (`src/allMonitors.tsx`), not `/monitors?limit=100`: the status page editor once saved only what it had
  loaded, which dropped monitors past the first hundred.
