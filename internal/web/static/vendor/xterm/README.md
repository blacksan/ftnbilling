# xterm.js (vendored)

Used by the live terminal on the Tools page (`/admin/tools`) and its standalone page (`/admin/tools/term`), loaded by
`static/term.js`. Served from this server; nothing is loaded from a CDN. MIT licence (see `LICENSE`, `LICENSE.addon-fit`).

- `@xterm/xterm` **6.0.0**, tarball integrity (`npm view @xterm/xterm@6.0.0 dist.integrity`, checked against the downloaded `.tgz`):
  `sha512-TQwDdQGtwwDt+2cgKDLn0IRaSxYu1tSUjgKarSDkUM0ZNiSRXFpjxEsvc/Zgc5kq5omJ+V0a8/kIM2WD3sMOYg==`
- `@xterm/addon-fit` **0.11.0**:
  `sha512-jYcgT6xtVYhnhgxh3QgYDnnNMYTcf8ElbxxFzX0IZo+vabQqSPAjC3c1wJrKB5E19VwQei89QCiZZP86DCPF7g==`
- Files, copied unmodified from the tarballs:

| File | From | sha256 |
|---|---|---|
| `xterm.mjs` | `@xterm/xterm` `lib/xterm.mjs` | `b336ec65a086c056d4804b3d4c2347da5663d3f23c3f25be866467bd8857ad59` |
| `xterm.css` | `@xterm/xterm` `css/xterm.css` | `854a7c0fb70e8b1a083c16797ab827299fb18744f5ad34f227b48337e33293c6` |
| `addon-fit.mjs` | `@xterm/addon-fit` `lib/addon-fit.mjs` | `2d87e1bddc73be9111de8beee5370c3bb7aac9c94e18e6f245f02ca741ef1769` |
| `LICENSE` | `@xterm/xterm` `LICENSE` | `b569f629d00f2626a8100df2a1798210535621e42164dfd426a6fe5aac7b0ccd` |
| `LICENSE.addon-fit` | `@xterm/addon-fit` `LICENSE` | `e256f01188af527e4d06d21d06fbf785ae9c50d4b328bf03cbe0ba7f0aa4228f` |

The bundle uses no `eval` or `new Function`, so it runs under `script-src 'self'`. It sets element styles through the DOM
(the admin policy already allows inline styles for that); no inline script is involved. The `.map` files are not vendored
(the `sourceMappingURL` comment at the end of the two scripts then 404s in devtools, which is harmless).

## Updating

In an empty scratch directory: `npm pack @xterm/xterm@<version> @xterm/addon-fit@<version>` (never run their scripts), compare
the sha512 of each `.tgz` with `npm view <name>@<version> dist.integrity`, copy the files above over these and update this file.
`go test ./internal/web/` checks that the files are present and that their sha256 match the table.
