# Store advisories by source and serve them by component

We commit one pretty-printed JSON file per source vulnerability and affected component under `data/<source>/`. This keeps individual changes reviewable and lets builds run without feed credentials. Each successful Wordfence refresh replaces the full snapshot, removing withdrawn entries.

Builds combine reports from all sources into one compact JSON array per component. Advisory order within each array is unspecified. Reports from different sources stay separate even when they share a CVE. Writing these arrays to the Git-ignored `assets/advisories/` directory keeps generated files outside source discovery.

By default the server reads each requested array from disk so it follows snapshot replacements. This keeps the Go binary independent of the advisory snapshot, so deployments must ship the generated directory alongside the binary. `ADVISORIES_DIR` defaults to `assets/advisories` locally and is set to `/app/assets/advisories` in Docker.

Fly.io deploys a new image for each snapshot and sets `WP_SEC_ADV_STATIC_ADVISORIES=1`. In this mode each server caches up to 4,096 package lookups, including misses, with a 16 MiB budget for keys and advisory bytes. Read failures are retried on the next request. Leave the variable unset if the snapshot can change while the server is running.
