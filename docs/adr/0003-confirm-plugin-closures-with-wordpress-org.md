# Confirm plugin closures with WordPress.org

Roots includes inactive plugins that WordPress.org cannot find. We use Roots for discovery and require a matching WordPress.org closure response before listing a plugin. Only a matching open response retires the entry, even if Roots drops the slug.

The project maintainer approved use of the public Roots and WordPress.org APIs for [issue #770](https://github.com/typisttech/wpsecadv/issues/770). We publish the confirmed facts and credit both sources. We do not redistribute the raw inventory or claim a separate license grant from either provider.

## Generation and testing

We follow the `internal/packagist` layout. The `internal/closure` package owns its generator under `gen`. A Go template writes the sorted, verified slugs and the verification history to `closed_gen.go`. A single atomic rename keeps the lookup and its evidence together even if the refresh stops unexpectedly. The next refresh reads `SnapshotJSON` from that file after taking the publication lock. The server uses this lookup directly, so it can start without decoding verification history. A single multiline string keeps the Go compiler and linters from processing tens of thousands of individual literals.

Each Composer policy case has its own file in `e2e/scripts/testdata/*.txtar` and runs in the existing end-to-end job. The scripts check what Composer reports, installs, and blocks, including the effect on an existing lockfile. Each script controls which plugins the local repository lists as closed. A real plugin can then reopen without blocking deployment of the corrected snapshot.

## Serving Composer filters

The HTTP server accepts a Composer filter. The filter supplies the repository JSON. Each package lookup returns the filter JSON and a revalidation decision together. This keeps the list name, vendor mappings, and finding format in `internal/closure`. The server revalidates even a cached miss because a later snapshot can add a package to the list. Without a filter, the repository serves advisory metadata alone.

## Consequences

A temporary outage can prolong a block after a plugin reopens. We keep the last verification time so operators can identify stale entries. Expiring entries on a timer would also lift blocks on plugins that remain closed.

Each finding has a stable ID, `WPSECADV/WPORG/CLOSED/PLUGIN/<slug>`. The ID identifies the plugin across versions and closure periods. An exception also applies if the plugin reopens and closes again.

We limit matches to the two plugin vendors with known slug mappings. Applying the advisory fallback to a custom vendor could block an unrelated package with the same name.
