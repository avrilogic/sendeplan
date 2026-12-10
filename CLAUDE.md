# sendeplan

TV guide, browser TV and feeds for the Telekom's IPTV. Go backend
(`cmd/sendeplan`, `internal/`), ConnectRPC API (`proto/`, generated code
committed in `gen/` and `web/src/lib/gen/`), SvelteKit 3 UI in `web/`.

- `make check` before committing; `make gen` after changing `proto/`.
- Commit subjects: lowercase `<area>: <what>`.
- UI imports use `#lib/...` with the file extension (`.js`, `/index.js`,
  `.svelte.js`): SvelteKit 3 subpath imports resolve nothing implicitly.
- shadcn-svelte components in `web/src/lib/components/ui/` are generated:
  change them only by re-adding (`npx shadcn-svelte add`).
- Every API procedure needs an entry in `internal/auth/interceptor.go`;
  unknown procedures are refused.
- This repo is public (mirrored to GitHub): no hostnames, addresses or
  secrets of an installation in it. Deploying one lives elsewhere.
