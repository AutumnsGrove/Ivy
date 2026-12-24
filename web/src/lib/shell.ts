// Ivy's half of the shell cache rule (homelab docs/project-start.md §2.16, Ivy issue #29): its cache prefix
// and the paths that are always data. Everything else — the precache list, the fetch decision, the build key,
// the worker itself — is the house package, `@autumnsgrove/shell`, and `shell.test.ts` runs that package's
// conformance kit against this policy, so every app is held to the same cases.
//
// Ivy holds mail, so the data-path half of the rule is the one that matters most here: the API (every
// message, attachment, account and photo is under it) and the health probe are never answered from a cache.
// Only the app's own build — the shell, its hashed files and the static files — is cached.
//
// The conformance kit is deliberately NOT imported here: the worker entry imports this file, and the kit is
// test code — importing it here would ship it inside service-worker.js.

import type { Policy } from '@autumnsgrove/shell';

/** Every cache Ivy owns starts with this, so activation drops only its own old versions. */
export const CACHE_PREFIX = 'ivy-shell-';

export const policy: Policy = {
	cachePrefix: CACHE_PREFIX,
	dataPaths: ['/api', '/healthz']
};
