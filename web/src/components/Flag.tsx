import { FLAGS } from '../flags'

/** A location's flag, decorative: the location's name beside it says the same thing in text. Nothing for an unknown or missing country. */
export function Flag({ country }: { country?: string }) {
  const src = country ? FLAGS[country.toUpperCase()] : undefined
  if (!src) return null
  return <img className="flag" src={src} alt="" width={18} height={12} />
}

/** A location's name with its flag in front. */
export function LocationName({ name, country }: { name: string; country?: string }) {
  return (
    <span className="location-name">
      <Flag country={country} />
      {name}
    </span>
  )
}
