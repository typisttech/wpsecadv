# WordPress.org closure data

## Sources and coverage

The [generated list](../internal/closure/closed_gen.go) contains plugin slugs. A listing says nothing about permanence or severity.

[Roots WP Packages](https://wp-packages.org/docs#api-closed-packages) supplies inactive plugin slugs. Its inventory can omit historical, deleted, or undiscovered plugins. We also check every previously confirmed slug. We discard duplicate names and exclude names that Composer cannot use.

The [WordPress.org Plugins API v1.2](https://api.wordpress.org/plugins/info/1.2/) supplies the status. Its bulk endpoint returns results by slug. The refresh log shows how many candidates were checked, how many are listed, and how many checks were inconclusive.

| Result for the requested slug | Effect |
| --- | --- |
| Matching slug with `error: "closed"` and `closed: true`, including HTTP 404 | Record the closure. |
| HTTP 200 with a matching slug, a version, and no error or closure field | Remove any previous closure. |
| Missing, mismatched, or inconclusive result | Leave the list unchanged for that slug and count it as unknown. |

## Refresh and deployment

The **Update closed plugins** workflow runs daily at 04:19 UTC. It opens a pull request when the slug list changes. Each consumer chooses whether to [enable the policy](closed-plugins.md).

Self-hosters can build from the committed list without contacting either API. To refresh it, run `mise run gen:closures` at the repository root. The command requests one inventory and checks up to 100 slugs per request, one batch at a time. It waits one second between batches. Requests time out after 30 seconds. Transport failures, HTTP 429, and server errors allow two retries with exponential backoff and jitter. The client respects `Retry-After`.

An empty inventory, a failed batch request, malformed batch JSON, or a run with no conclusive answers leaves the previous list intact. The generator stages the new list before replacing `closed_gen.go` in a single rename. See the [decision record](adr/0003-confirm-plugin-closures-with-wordpress-org.md).

Run `go test ./internal/closure` from the repository root to check the generated slugs and the findings for both supported vendors.

Rebuild and redeploy the server to publish changes.

## Freshness

Allow about 50 hours plus merge and deployment time under normal conditions. This estimate includes an hourly inventory check, an hour of inventory caching, about 24 hours of WordPress.org caching, and the daily refresh. A refresh can take up to one more hour. Missing results can stay cached for 48 hours. Failed checks and incomplete discovery have no fixed staleness limit. Check the linked WordPress.org page for the current status.

Canonical plugin metadata and misses require HTTP revalidation. Server errors use `no-store`. The build supplies `Last-Modified`. Previously cached repository metadata can take up to 13 hours to expire after the initial upgrade. Composer can reuse its local copy of the old repository manifest for another 10 minutes. During that interval even a strict audit can miss closures.
