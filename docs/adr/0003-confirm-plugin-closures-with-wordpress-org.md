# Confirm plugin closures with WordPress.org

Roots lists inactive plugins that WordPress.org sometimes cannot find. Blocking every slug from Roots would therefore block packages whose status we cannot confirm.

## Which plugins to list

We use the public [Roots and WordPress.org APIs](../closure-data.md#sources-and-coverage) with the maintainer’s approval for [issue #770](https://github.com/typisttech/wpsecadv/issues/770). Roots supplies candidates. Only a matching WordPress.org response can add or remove a plugin.

We recheck listed plugins even if Roots drops them. Inconclusive replies leave the list unchanged. This can prolong a block after a plugin reopens, but a temporary outage cannot lift a block.

The generator follows the `internal/packagist` layout. It publishes only [the sorted slugs](../../internal/closure/closed_gen.go) in one rename. We chose a single Go constant to keep the lookup and the input to the next refresh together. We omit per-plugin history, closure reasons, and the raw upstream responses. Operators must check WordPress.org for a plugin’s current status.

## What Composer sees

Closure is a separate, opt-in Composer filter. The HTTP server asks the filter for repository metadata, package findings, and whether a response needs revalidation. A cached miss for a supported vendor needs revalidation because a later refresh can list that plugin.

Only `wp-plugin` and `wpackagist-plugin` have verified slug mappings. The advisory fallback for custom vendors could block unrelated packages if used for closures. Both supported vendors share the ID `WPSECADV/WPORG/CLOSED/PLUGIN/<slug>` across versions and closure periods.

## What we test

Go tests check the compiled list and the metadata consumers receive. Each Composer scenario runs in its own `e2e/scripts/testdata/closure_*.txtar` file in the existing end-to-end job. The scripts share local package fixtures and control which plugins are listed. No test depends on a particular real plugin staying closed.

Upgrade cases start the server without a filter, then enable it at the same URL. This lets Composer use its existing lockfile. We check audit results, exit codes, installation, dependency resolution, and whether the lockfile changed.
