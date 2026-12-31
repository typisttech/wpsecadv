# Confirm plugin closures with WordPress.org

Roots includes inactive plugins that WordPress.org cannot find. We use Roots for discovery and require a matching WordPress.org closure response before listing a plugin. Only a matching open response retires the entry, even if Roots drops the slug.

## Consequences

A temporary outage can prolong a block after a plugin reopens. We keep the last verification time so operators can identify stale entries. Expiring entries on a timer would also lift blocks on plugins that remain closed.

Each finding has a stable ID, `WPSECADV/CLOSED/<slug>`. The ID identifies the plugin across versions and closure periods. An exception also applies if the plugin reopens and closes again.

We limit matches to the two plugin vendors with known slug mappings. Applying the advisory fallback to a custom vendor could block an unrelated package with the same name.
