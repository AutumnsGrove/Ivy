# Ivy app icon

The master is `web/static/app-icon.svg`: an inbox tray with a V lip and an ivy sprig growing out of it,
hand-authored on a 32 unit grid, flat, two accents on the page tone. It is the only source of the art;
every other file in `web/static/` is generated from it and committed, and nothing regenerates them at
build time.

```
homelab/scripts/make_icons.sh web/static/app-icon.svg web/static
```

The script uses macOS's `sips`, refuses a master that is not square, and writes `favicon.svg` (a copy of
the master), `favicon-32.png`, `apple-touch-icon.png` (180, opaque), `icon-192.png`, `icon-512.png`,
`maskable-192.png` and `maskable-512.png`. The mark stays inside the central 80% circle, so the same
master is both the `any` and the `maskable` art.

`icon-rounded.png` is the README's copy, and the only file here: the same master rendered at 512 with a
22.4% corner radius on a transparent background, because GitHub strips `style`, so the README cannot round
the tile itself. It is not part of the app set and no manifest lists it; it only has to be redrawn when the
master is.

What the art is, why the tray's lip dips to a point, and what was rejected are on the board at
`docs/design/icon.html`. The colours are `#070d13` (the page tone, also `theme_color` in the manifest),
`#c4b5fd` (the moonlight-lilac accent, the tray) and `#4ade80` (the green accent, the sprig).

The 1024 px image-model renders this replaced are in git history only: the house rule asks for one
hand-authored, flat, original master per app, with no photograph or generated art in the repo.
