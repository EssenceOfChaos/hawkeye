// Country flags beside check location names (Untitled UI's rectangle flags, web/src/assets/flags/<CC>.svg). Every file in that folder is picked
// up here, so a new location only needs its country's flag added there; src/flags.test.tsx checks infra/regions.json against the folder.
const files = import.meta.glob<string>('./assets/flags/*.svg', { eager: true, query: '?url', import: 'default' })

/** Each flag's address, by upper-case country code. */
export const FLAGS: Record<string, string> = Object.fromEntries(
  Object.entries(files).map(([path, url]) => [path.slice(path.lastIndexOf('/') + 1, -'.svg'.length), url]),
)

/** The countries with a flag, for the test that checks every location has one. */
export const flagCountries = () => Object.keys(FLAGS)
