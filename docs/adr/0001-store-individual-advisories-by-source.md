# Store advisories by source and serve them by component

We commit one pretty-printed JSON file per source vulnerability and affected component under `data/<source>/`. This keeps individual changes reviewable and lets builds run without feed credentials. Each successful Wordfence refresh replaces the full snapshot, removing withdrawn entries.

Builds combine reports from all sources into one compact JSON array per component, sorted by advisory ID. Reports from different sources stay separate even when they share a CVE. Writing these arrays to the Git-ignored `dist/advisories/` directory keeps generated files outside source discovery.

The server reads each requested array from disk and relies on the operating system’s file cache. This keeps the Go binary independent of the advisory snapshot, so deployments must ship the generated directory alongside the binary. `ADVISORIES_DIR` defaults to `dist/advisories` locally and is set to `/advisories` in Docker.
