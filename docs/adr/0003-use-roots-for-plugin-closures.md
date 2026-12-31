# Use Roots WP Packages for plugin closures

For [issue #770](https://github.com/typisttech/wpsecadv/issues/770), the maintainer chose [Roots WP Packages](../closure-data.md#sources-and-coverage) as the sole source of closed plugins. One request supplies the entire list. We do not query WordPress.org or reconcile the response with earlier runs.

We accept that Roots can list a plugin that WordPress.org still serves or cannot find. A missing slug also drops out on the next successful refresh, even if Roots omitted it by mistake. Composer names Roots in the finding and links to the plugin page for users to investigate.

We commit one sorted slug per line in `data/roots/closed/plugins.txt`. Plain text keeps changes easy to compare and needs no Go template. The offline asset build copies the file to `assets/closed-plugins.txt`. We keep no per-plugin history or raw responses.

At startup, `cmd/serve` loads the closure filter alongside the advisory repository and passes both to the HTTP server. Loading the file once keeps disk reads out of package requests. Deployments can replace the file and restart the same binary. The server accepts a generic filter interface, so it needs no knowledge of the closure file or its format.

## What Composer sees

Closure is a separate, opt-in Composer filter. The static [repository manifest](../../internal/server/static/packages.json) sets `wp-org-closed.enabled` to `false` at the maintainer’s request. Composer 2.10.3 and 2.11.4 skip a disabled list even when the project enables both the repository filter and its policy. Operators must enable the list before a project can use it. This setting controls Composer discovery. Package metadata still includes closure findings.

The HTTP server asks the filter only for package findings and whether a response needs revalidation. A cached miss for a supported vendor needs revalidation because a later refresh can list that plugin.

Only `wp-plugin` and `wpackagist-plugin` have verified slug mappings. The advisory fallback for custom vendors could block unrelated packages if used for closures. Both supported vendors share the ID `WPSECADV/WPORG/CLOSED/PLUGIN/<slug>` across versions and closure periods.

## What we test

Each Composer scenario runs in its own `e2e/scripts/testdata/closure_*.txtar` file. The scripts define the consumer’s Composer project. All package metadata comes from `WPSECADV_SERVER_URL`. Local runs use the assets built from committed data.

The disabled case uses the server manifest directly. For enabled cases, `manifest --enable-closures` reads that manifest, enables the list in the script’s working directory and points `metadata-url` back to the same server. Upgrade cases use the same local repository URL throughout and enable the list after resolving dependencies. After the switch, `--no-cache` makes Composer fetch the updated manifest. Only setup commands that must resolve blocked packages use `--no-blocking`. The opt-in script locks a dependency once and audits it before, during and after opt-in. The scripts check Composer’s exit codes, standard output and standard error.

The closure cases use `scroll-watcher`. The mixed cases use `display-widgets` and its advisory for CVE-2015-9438. If the underlying data changes, check the server response and update the affected cases.
