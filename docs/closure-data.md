# Closed plugin data

## Sources and coverage

The daily refresh sends one GET request to the [Roots WP Packages closed plugin endpoint](https://wp-packages.org/api/packages/wp-plugin/closed). The generator keeps unique slugs that Composer accepts, sorts them, and replaces the committed list in `data/roots/closed/plugins.txt` in one rename.

Roots determines which plugins appear. We do not query WordPress.org. The two services can disagree, and Roots may miss historical or deleted plugins. See the [decision record](adr/0003-use-roots-for-plugin-closures.md).

## Refresh and deployment

The **Update closed plugins** workflow runs daily at 04:19 UTC. It opens a pull request when the slug list changes.

Run these commands from the repository root.

| Command | Result |
| --- | --- |
| `mise run gen:closures` | Refreshes `data/roots/closed/plugins.txt` from Roots. |
| `go test ./internal/closure` | Checks the committed list and findings for both plugin vendors. |
| `mise run gen:assets` | Builds the advisories and copies the list to `assets/closed-plugins.txt` offline. |

A failed request, malformed JSON, or a response with no valid slugs leaves the previous source file intact.

The server reads `CLOSED_PLUGINS_FILE` once at startup. It defaults to `assets/closed-plugins.txt`. The Docker image includes the file at `/app/assets/closed-plugins.txt`. A missing file or invalid slug stops startup.

For a standalone deployment, replace the asset and restart the server. You can reuse the binary. For Docker, rebuild and deploy the image. Updating the list leaves the [manifest setting](closed-plugins.md#enable-the-list-on-a-self-hosted-server) unchanged.

## Freshness

A change must first appear in the Roots feed. Allow up to another day for the scheduled refresh, plus time to merge and deploy. A failed refresh or a delay at Roots can leave the list stale for longer.

Canonical plugin metadata and misses require HTTP revalidation. Server errors use `no-store`. The build supplies `Last-Modified`. Previously cached repository metadata can take up to 13 hours to expire after the initial upgrade. Composer can reuse its local copy of the old repository manifest for another 10 minutes. During that interval even a strict audit can miss closures.
