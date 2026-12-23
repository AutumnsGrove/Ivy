/// <reference no-default-lib="true" />
/// <reference lib="esnext" />
/// <reference lib="webworker" />

// The shell-caching worker (homelab rule 2.16, Ivy issue #29). All of it is the house package: the precache
// list, the cache-first fetch decision, the kept previous build, the cache reads that pass `ignoreVary` and
// the install/activate/fetch wiring live in `@autumnsgrove/shell`. What stays here is the one thing that is
// Ivy's own — the kit 3 imports that hand over this build's file lists and its digest (vite.config.ts makes
// `version` the content digest of the build's sources, so a release turns the cache over and
// `_app/version.json` moves).

import { version } from '$app/env';
import { assets, immutable } from '$app/manifest';
import { shellWorker } from '@autumnsgrove/shell';
import { policy } from '../lib/shell';

shellWorker({ ...policy, version, immutable, assets });
