import { defineConfig, devices } from '@playwright/test';

// Phone is the primary device (Safari on iPhone), so it runs on WebKit; desktop on Chromium.
const PORT = 4173;

export default defineConfig({
	testDir: 'e2e',
	// smoke.spec.ts runs the real binary through playwright.smoke.config.ts, not
	// against this Vite + mock server.
	testIgnore: ['smoke.spec.ts'],
	fullyParallel: true,
	// Each worker is a whole browser against a dev server on the same machine; the
	// default (half the cores) made a laptop crawl. CI keeps the default.
	workers: process.env.CI ? undefined : 2,
	reporter: 'list',
	use: {
		baseURL: `http://localhost:${PORT}`,
		trace: 'retain-on-failure',
		// The app ships a shell-caching service worker (homelab rule 2.16). Playwright's page.route does not
		// intercept requests a worker handles, so the API fixtures in e2e/api.ts would be bypassed once the
		// worker controls the page. This suite is about the app's screens, not the cache; block the worker
		// here and let the smoke suite (the real binary) and the unit tests cover the worker.
		serviceWorkers: 'block'
	},
	webServer: {
		command: `pnpm exec vite dev --port ${PORT} --strictPort`,
		url: `http://localhost:${PORT}`,
		reuseExistingServer: true,
		timeout: 120_000
	},
	projects: [
		{ name: 'phone', use: { ...devices['iPhone 14'] } },
		{ name: 'desktop', use: { browserName: 'chromium', viewport: { width: 1440, height: 860 } } }
	]
});
