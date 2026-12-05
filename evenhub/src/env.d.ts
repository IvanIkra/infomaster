/// <reference types="vite/client" />

/** The server's address (https://host), set at build time from .env. */
declare const __ORIGIN__: string

interface ImportMetaEnv {
  /** Dev server only: a key to store when none is stored yet, so the simulator can be tried without typing. */
  readonly VITE_DEV_KEY?: string
}
