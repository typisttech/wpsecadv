# Closed plugin data

## Sources and coverage

The daily refresh sends one GET request to the [Roots WP Packages closed plugin endpoint](https://wp-packages.org/api/packages/wp-plugin/closed). The generator keeps unique slugs that Composer accepts, sorts them, and replaces the [generated list](../internal/closure/closed_gen.go) in one rename.

Roots determines which plugins appear. We do not query WordPress.org. The two services can disagree, and Roots may miss historical or deleted plugins. See the [decision record](adr/0003-use-roots-for-plugin-closures.md).

## Refresh and deployment

The **Update closed plugins** workflow runs daily at 04:19 UTC. It opens a pull request when the slug list changes.

Self-hosters can build from the committed list offline. To refresh it, run `mise run gen:closures` at the repository root. A failed request, malformed JSON, or a response with no valid slugs leaves the previous file intact.

Run `go test ./internal/closure` to check the compiled list and findings for both supported vendors. Rebuild and redeploy the server to publish changes. Refreshing the slugs leaves the list disabled unless the operator [enables it in the manifest](closed-plugins.md#enable-the-list-on-a-self-hosted-server).

## Freshness

A change must first appear in the Roots feed. Allow up to another day for the scheduled refresh, plus time to merge and deploy. A failed refresh or a delay at Roots can leave the list stale for longer.

Canonical plugin metadata and misses require HTTP revalidation. Server errors use `no-store`. The build supplies `Last-Modified`. Previously cached repository metadata can take up to 13 hours to expire after the initial upgrade. Composer can reuse its local copy of the old repository manifest for another 10 minutes. During that interval even a strict audit can miss closures.
