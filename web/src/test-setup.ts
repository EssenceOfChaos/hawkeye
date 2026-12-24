import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach } from 'vitest'

afterEach(cleanup)
// AuthProvider remembers a signed-in browser (src/auth.ts): one test's sign-in must not change how the next one's pages start.
afterEach(() => globalThis.localStorage?.removeItem('hawkeye_signed_in')) // absent in the Node-environment tests

// jsdom has no layout engine or ResizeObserver; charts need a stub to mount.
class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= ResizeObserverStub as unknown as typeof ResizeObserver
