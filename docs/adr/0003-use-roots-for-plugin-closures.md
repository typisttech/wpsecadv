# Use Roots WP Packages for plugin closures

For [issue #770](https://github.com/typisttech/wpsecadv/issues/770), the maintainer chose [Roots WP Packages](../closure-data.md#sources-and-coverage) as the sole source of closed plugins. One request supplies the entire list. We do not query WordPress.org or reconcile the response with earlier runs.

We accept that Roots can list a plugin that WordPress.org still serves or cannot find. A missing slug also drops out on the next successful refresh, even if Roots omitted it by mistake. Composer names Roots in the finding and links to the plugin page for users to investigate.

The generator follows the `internal/packagist` layout. It publishes only [the sorted slugs](../../internal/closure/closed_gen.go) as a Go constant. We keep no per-plugin history or raw responses.

## What Composer sees

Closure is a separate, opt-in Composer filter. The static [repository manifest](../../internal/server/static/packages.json) advertises `wp-org-closed` in every build. The HTTP server asks the filter only for package findings and whether a response needs revalidation. A cached miss for a supported vendor needs revalidation because a later refresh can list that plugin.

Only `wp-plugin` and `wpackagist-plugin` have verified slug mappings. The advisory fallback for custom vendors could block unrelated packages if used for closures. Both supported vendors share the ID `WPSECADV/WPORG/CLOSED/PLUGIN/<slug>` across versions and closure periods.

## What we test

Go tests check the compiled list and the metadata consumers receive. Each Composer scenario runs in its own `e2e/scripts/testdata/closure_*.txtar` file in the existing end-to-end job. The scripts share local package fixtures and control which plugins are listed. No test depends on a particular real plugin staying closed.

Upgrade cases serve the previous manifest first, then switch to the current manifest and package findings at the same URL. This lets Composer use its existing lockfile. We check audit results, exit codes, installation, dependency resolution, and whether the lockfile changed.
