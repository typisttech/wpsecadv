# WordPress.org closure data

## Sources and coverage

The [generated Go file](../internal/closure/closed_gen.go) contains the sorted list of closed slugs. The [JSON snapshot](../internal/closure/snapshot.json) records the inventory URL, the status source, and the UTC start time of the last published check. An absent `checked` field means that no refresh has run.

[Roots WP Packages](https://wp-packages.org/docs#api-closed-packages) supplies inactive plugin slugs. Its inventory can omit historical, deleted, or undiscovered plugins. We also check every previously confirmed slug. We discard duplicate names and exclude names that Composer cannot use.

The [WordPress.org Plugins API v1.2](https://api.wordpress.org/plugins/info/1.2/) supplies the status. Its bulk endpoint returns results by slug. We publish verified closure observations and aggregate counts. We do not republish the Roots inventory or the full WordPress.org responses.

| Result for the requested slug | Effect |
| --- | --- |
| Matching slug with `error: "closed"` and `closed: true`, including HTTP 404 | Record the closure. |
| HTTP 200 with a matching slug, a version, and no error or closure field | Remove any previous closure. |
| Missing, mismatched, or inconclusive result | Keep any previous observation and count the slug as unknown. |

The snapshot counts distinct candidates, unknown results, and excluded inventory entries. Each closed slug has first and last verification times for the current closure. WordPress.org can infer a closure date or withhold the reason for 60 days. We retain public dates and reasons when available. We do not infer permanence or severity.

## Refresh and deployment

The **Update closed plugins** workflow runs daily at 04:19 UTC. It opens a pull request with the updated snapshot and any changes to the slug list. Each consumer chooses whether to [enable the policy](closed-plugins.md).

Self-hosters can use the committed snapshot or run `mise run gen:closures` at the repository root. The command requests one inventory and checks up to 100 slugs per request, one batch at a time. It waits one second between batches. Requests time out after 30 seconds. Transport failures, HTTP 429, and server errors allow two retries with exponential backoff and jitter. The client respects `Retry-After`.

An empty inventory, a failed batch request, malformed batch JSON, or a run with no conclusive answers leaves both files intact. The generator validates and stages both files before replacing them. See [why we retain observations](adr/0003-confirm-plugin-closures-with-wordpress-org.md).

If a refresh stops while replacing the files, `closed_gen.go` may be missing. Run `go run ./gen -offline` from `internal/closure` to rebuild it from `snapshot.json` without contacting either API.

Run `go test ./internal/closure/...` from the repository root to validate the snapshot and check that the compiled lookup matches it.

Rebuild and redeploy the server after a refresh. The binary includes only the verified slugs. Docker builds and advisory generation need no access to either closure API.

## Freshness

Allow about 50 hours plus merge and deployment time under normal conditions. This estimate includes an hourly inventory check, an hour of inventory caching, about 24 hours of WordPress.org caching, and the daily refresh. A refresh can take up to one more hour. Missing results can stay cached for 48 hours. Failed checks and incomplete discovery have no fixed staleness limit. Check `lastVerified` before you rely on an old finding.

Canonical plugin metadata and misses require HTTP revalidation. Server errors use `no-store`. The build supplies `Last-Modified`. Previously cached repository metadata can take up to 13 hours to expire after the initial upgrade. Composer can reuse its local copy of the old repository manifest for another 10 minutes. During that interval even a strict audit can miss closures.
