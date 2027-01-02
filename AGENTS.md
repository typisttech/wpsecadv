## Searching the repository

Only read or list `data/` and `assets/` when the task requires generated
advisories or closure data. From the repository root, exclude both directories by default.

```sh
git status --short -- . ':!data' ':!assets'
git diff --stat -- . ':!data' ':!assets'
rg -g '!/data/**' -g '!/assets/**' 'pattern'
```

## Closed plugin list

Keep the large slug list out of agent context. Do not open, print, or manually
edit `data/roots/closed/plugins.txt` or `assets/closed-plugins.txt`. Exclude them
from searches and patch output. Use counts, checksums, and tests for review.

Run `mise run gen:closures` to refresh the committed list from Roots WP Packages.
Do not query WordPress.org. Run `mise run gen:assets` to copy the list into
`assets/` offline and `go test ./internal/closure` to verify the generated data.
See [closure data](docs/closure-data.md).

## Advisory generation

Never run `go generate ./...`. It builds assets before refreshing Wordfence.
Use `mise run gen` for a full refresh or `mise run gen:assets` to build from
the committed data without fetching feeds.

- Run the Wordfence refresh and asset generation sequentially. The combiner
  assumes the source directories stay unchanged until it finishes.
- Assume all source directories are readable. We accept that `fs.Glob` ignores
  directory read errors and the combiner may publish an incomplete snapshot.
- Both generators accept `-tmp` (default `.tmp` relative to the working directory).
  The `go:generate` directives point it at the repository-root `.tmp/`.
  Each run stages in a unique `run-*` directory before taking the publication lock.
- Keep `-tmp` on the destination filesystem for `os.Rename`. When using custom
  paths, keep it outside the snapshot destination.
- Remove each run's workspace after publication or successful rollback.
  If rollback fails, preserve the workspace and recover the original snapshot
  from the backup path in the error before cleaning up.
- Advisory order in `assets/` is unspecified. Do not sort the generated arrays
  or require a particular order in tests.

## Go filesystem access

Prefer `os.Root` for filesystem operations within a directory. Pass the open
`*os.Root` to helpers and use its methods with relative paths. Use `os.Rename`
for moves between roots on the same filesystem.

Do not special-case `syscall.ENAMETOOLONG` or impose a fixed slug length.
We accept HTTP 500 when an advisory filename exceeds the filesystem limit.
