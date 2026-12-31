# WordPress.org closure data

## Sources and coverage

The [snapshot](../internal/closure/snapshot.json) records the inventory URL, the status source, and the UTC start time of the last published check. An absent `checked` field means that no refresh has run.

[Roots WP Packages](https://wp-packages.org/docs#api-closed-packages) supplies inactive plugin slugs. Its inventory can omit historical, deleted, or undiscovered plugins. We also check every previously confirmed slug. We discard duplicate names and exclude names that Composer cannot use.

The [WordPress.org Plugins API v1.2](https://api.wordpress.org/plugins/info/1.2/) supplies the status. We verified the bulk response on 31 December 2026. A request for 100 slugs returned a map with 99 closed plugins and one generic missing result.

| Result for the requested slug | Effect |
| --- | --- |
| Matching slug with `error: "closed"` and `closed: true`, including HTTP 404 | Record the closure. |
| HTTP 200 with a matching slug, a version, and no error or closure field | Remove any previous closure. |
| Missing, mismatched, or inconclusive result | Keep any previous observation and count the slug as unknown. |

The snapshot counts distinct candidates, unknown results, and excluded inventory entries. Each closed slug has first and last verification times for the current closure. WordPress.org can infer a closure date or withhold the reason for 60 days. We retain public dates and reasons when available. We do not infer permanence or severity.

## Refresh and deployment

The upstream documentation does not establish redistribution rights for the inventory or API data. Before public rollout, confirm permitted request volume, redistribution, and attribution with both providers. The repository variable `WP_ORG_CLOSURES_APPROVED=true` enables the **Update closed plugins** workflow after that review. This control governs publication. Each consumer still chooses whether to [enable the policy](closed-plugins.md).

The workflow runs daily at 04:19 UTC and opens a separate snapshot pull request. Self-hosters can run `go run ./cmd/closures` at the repository root after they confirm the terms. The command requests one inventory and checks up to 100 slugs per request, one batch at a time. It waits one second between batches. Requests time out after 30 seconds. Transport failures, HTTP 429, and server errors allow two retries with exponential backoff and jitter. The client respects `Retry-After`.

An empty inventory, a failed batch request, malformed batch JSON, or a run with no conclusive answers leaves the previous file intact. The generator validates the replacement before an atomic rename. See [why we retain observations](adr/0003-confirm-plugin-closures-with-wordpress-org.md).

Rebuild and redeploy the server after a refresh. Go embeds the snapshot in the binary. The server validates it at startup. Docker builds and advisory generation need no access to either closure API.

## Freshness

Allow about 50 hours plus merge and deployment time under normal conditions. This estimate includes an hourly inventory check, an hour of inventory caching, about 24 hours of WordPress.org caching, and the daily refresh. A refresh can take up to one more hour. Missing results can stay cached for 48 hours. Failed checks and incomplete discovery have no fixed staleness limit. Check `lastVerified` before you rely on an old finding.

Canonical plugin metadata and misses require HTTP revalidation. Server errors use `no-store`. The build supplies `Last-Modified`. Previously cached repository metadata can take up to 13 hours to expire after the initial upgrade. Composer can reuse its local copy of the old repository manifest for another 10 minutes. During that interval even a strict audit can miss closures.
