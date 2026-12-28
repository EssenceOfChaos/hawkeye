import { Fragment } from 'react'

/** A post's title. An error code such as NET::ERR_CERT_DATE_INVALID may wrap after an underscore, so a phone never cuts a word in half. */
export function PostTitle({ title }: { title: string }) {
  return title.split(/(?<=_)/).map((part, i) => <Fragment key={i}>{i > 0 && <wbr />}{part}</Fragment>)
}
