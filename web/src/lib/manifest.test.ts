import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

/**
 * Issue 28: the Home Screen icon set, pinned.
 *
 * An installed app caches its icon, so a wrong entry is expensive to find: it shows up as a letter tile on a
 * phone and nowhere else. This reads what would ship and checks it against itself and against the files on disk:
 * every listed file exists, every declared size is the file's real size, no entry combines purposes, iOS gets its
 * touch icon, the shell links what the manifest lists, and the master is one square, flat, opaque drawing whose
 * field is the colour the phone paints at the edge of the screen.
 */

const staticDir = join(__dirname, '..', '..', 'static');
const shellURL = join(__dirname, '..', 'app.html');
const masterURL = join(staticDir, 'app-icon.svg');
const faviconURL = join(staticDir, 'favicon.svg');
const manifestURL = join(staticDir, 'manifest.webmanifest');

interface Icon {
	src: string;
	sizes: string;
	type: string;
	purpose: string;
}

interface Manifest {
	name: string;
	short_name: string;
	description: string;
	start_url: string;
	scope: string;
	display: string;
	background_color: string;
	theme_color: string;
	icons: Icon[];
}

const manifest = JSON.parse(readFileSync(manifestURL, 'utf8')) as Manifest;
const shell = readFileSync(shellURL, 'utf8');
const master = readFileSync(masterURL, 'utf8');
const favicon = readFileSync(faviconURL, 'utf8');

/** Every file the generator commits, whatever the manifest lists. */
const standardSet = [
	'favicon.svg',
	'favicon-32.png',
	'apple-touch-icon.png',
	'icon-192.png',
	'icon-512.png',
	'maskable-192.png',
	'maskable-512.png'
];

/** The pixel size a PNG declares in its own header. */
function pngSize(file: string): { width: number; height: number } {
	const buf = readFileSync(join(staticDir, file));
	const signature = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
	expect(buf.subarray(0, 8).equals(signature), `${file} is not a PNG`).toBe(true);
	// The IHDR chunk is always first: 8 signature bytes, 4 length, 4 type, then width and height.
	return { width: buf.readUInt32BE(16), height: buf.readUInt32BE(20) };
}

/** "192x192" to numbers, or null for "any". */
function declaredSize(sizes: string): { width: number; height: number } | null {
	const match = /^(\d+)x(\d+)$/.exec(sizes);
	return match ? { width: Number(match[1]), height: Number(match[2]) } : null;
}

/** The field is the first rect, and it has to be the whole viewBox. */
const field = /<rect width="32" height="32" fill="(#[0-9a-f]{6})"\/>/.exec(master);

describe('the manifest', () => {
	it('carries everything an install needs', () => {
		expect(manifest.name).toBe('Ivy');
		expect(manifest.short_name).toBe('Ivy');
		expect(manifest.description).toBeTruthy();
		expect(manifest.start_url).toBe('/');
		expect(manifest.scope).toBe('/');
		expect(manifest.display).toBe('standalone');
		expect(manifest.background_color).toMatch(/^#[0-9a-f]{6}$/);
		expect(manifest.theme_color).toMatch(/^#[0-9a-f]{6}$/);
		expect(manifest.icons.length).toBeGreaterThan(0);
	});

	it('lists files that are in the repository', () => {
		const missing = manifest.icons
			.map((icon) => icon.src.replace(/^\//, ''))
			.filter((file) => !existsSync(join(staticDir, file)));
		expect(missing).toEqual([]);
	});

	it('declares the size each file actually is', () => {
		for (const icon of manifest.icons) {
			const declared = declaredSize(icon.sizes);
			if (!declared) continue; // "any": the SVG, checked separately
			expect(pngSize(icon.src.replace(/^\//, '')), icon.src).toEqual(declared);
		}
	});

	it('keeps any and maskable on separate entries', () => {
		// One file declared "any maskable" is the classic mistake: the launcher's crop then eats the glyph.
		for (const icon of manifest.icons) {
			expect(['any', 'maskable'], icon.src).toContain(icon.purpose);
		}
		const purposes = new Set(manifest.icons.map((icon) => icon.purpose));
		expect(purposes).toEqual(new Set(['any', 'maskable']));
	});

	it('ships the vector for any size, and both PNG sizes for each purpose', () => {
		const any = manifest.icons.filter((icon) => icon.purpose === 'any');
		const maskable = manifest.icons.filter((icon) => icon.purpose === 'maskable');

		expect(any.find((icon) => icon.type === 'image/svg+xml')?.sizes).toBe('any');
		expect(any.map((icon) => icon.sizes)).toEqual(expect.arrayContaining(['192x192', '512x512']));
		expect(maskable.map((icon) => icon.sizes)).toEqual(expect.arrayContaining(['192x192', '512x512']));
	});

	it('paints the screen edge in the icon field', () => {
		// theme_color is the tone a phone paints behind the status bar, and background_color is what it paints
		// behind the splash. Either one off by a shade shows as a seam against the tile.
		expect(field, 'the master has no full bleed field').not.toBeNull();
		expect(manifest.theme_color).toBe(field?.[1]);
		expect(manifest.background_color).toBe(field?.[1]);
	});
});

describe('the files the generator commits', () => {
	it('writes the whole standard set', () => {
		const missing = standardSet.filter((file) => !existsSync(join(staticDir, file)));
		expect(missing).toEqual([]);
	});

	it('gives iOS an opaque touch icon at 180', () => {
		// iOS ignores every other icon for the Home Screen, and it adds its own corner mask on top of the art.
		expect(pngSize('apple-touch-icon.png')).toEqual({ width: 180, height: 180 });
	});

	it('keeps the browser favicon at 32', () => {
		expect(pngSize('favicon-32.png')).toEqual({ width: 32, height: 32 });
	});

	it('ships the master itself as the browser favicon', () => {
		// make_icons.sh copies the master to favicon.svg so there is one copy of the shapes. Nothing else keeps
		// the two files the same, and a stale favicon is invisible until it is in a tab: the PNGs cannot be
		// re-rendered here, but the vector can be compared.
		expect(favicon).toBe(master);
	});
});

describe('the master', () => {
	it('is declared at 512 on a 32 unit grid', () => {
		// make_icons.sh rasterises a master at the size it declares and then resamples, so an SVG declared at
		// 32 would make every committed PNG an upscaled 32 px bitmap.
		expect(master).toContain('viewBox="0 0 32 32"');
		expect(master).toContain('width="512"');
		expect(master).toContain('height="512"');
	});

	it('is square, opaque and full bleed', () => {
		// iOS masks the corners itself and ignores alpha, so a transparent margin becomes whatever it paints
		// behind the tile. The field is the first thing drawn and covers the whole viewBox.
		expect(master.indexOf('<rect width="32" height="32"')).toBeLessThan(master.indexOf('<path'));
		expect(master).not.toMatch(/opacity|fill-opacity|stroke-opacity/);
		expect(master).not.toMatch(/<image|<mask|<clipPath/);
	});

	it('is flat: three colours, no gradient or filter', () => {
		// The house rule is one hand-authored flat drawing per app. A gradient or a filter is the first sign
		// that this file was generated rather than drawn.
		expect(master).not.toMatch(/Gradient|<filter|<pattern|filter=|url\(#/);
		const colours = new Set(master.match(/#[0-9a-f]{6}/g));
		expect([...colours].sort()).toEqual(['#070d13', '#4ade80', '#c4b5fd']);
	});
});

describe('the shell', () => {
	it('links the touch icon, the vector and the manifest', () => {
		expect(shell).toContain('rel="apple-touch-icon" href="/apple-touch-icon.png"');
		expect(shell).toContain('rel="icon" href="/favicon.svg"');
		expect(shell).toContain('rel="manifest" href="/manifest.webmanifest"');
	});

	it('links nothing the set does not ship', () => {
		// icon-256 was a size in no standard and favicon.ico was a second copy of the art. Both are gone.
		expect(shell).not.toMatch(/icon-256|favicon\.ico/);
	});
});
