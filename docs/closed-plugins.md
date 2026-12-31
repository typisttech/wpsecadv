# Check a lockfile for closed WordPress plugins

WP Sec Adv ships with `wp-org-closed` disabled. Composer skips a disabled list even if a project explicitly requests it. These instructions require a repository that has enabled the list.

## Enable the list on a self-hosted server

Set `filter.lists.wp-org-closed.enabled` to `true` in [packages.json](../internal/server/static/packages.json), then rebuild and redeploy the server. Enabling the list makes it available to projects. Each project must still opt in.

## Configure a project

Use Composer 2.10 or later with [WP Sec Adv configured as a repository](../README.md#quick-start). You can audit an existing `composer.lock` without a Composer plugin. The policy covers `wp-plugin/*` and `wpackagist-plugin/*` at every version.

The policy follows the [Roots WP Packages closed list](closure-data.md#sources-and-coverage). Roots may still list a plugin that is available on WordPress.org. Check [how often the list updates](closure-data.md#freshness) before you block installations.

## Report closures

1. Merge this setting into your project's `composer.json`. Keep your other policies.

	```json
	{
		"config": {
			"policy": {
				"wp-org-closed": {
					"block": false,
					"audit": "report"
				}
			}
		}
	}
	```

2. Run `composer audit --locked`. For machine-readable results, run `composer audit --locked --format=json` and inspect `filter` by package name.
3. Check the linked WordPress.org page before you act. If the page is unavailable, check with the maintainer.

Composer reports the same finding ID, `WPSECADV/WPORG/CLOSED/PLUGIN/<slug>`, for both plugin vendors and all versions of the plugin.

Report mode keeps the audit exit code unchanged for closures. A closure alone establishes neither a vulnerability nor malware. Composer reports security advisories separately. ComSARIF v0.4.0 ignores `filter`, so the GitHub code scanning workflow cannot report these findings.

## Block closed plugins

For Composer 2.11.4, use this configuration to fail audits and block both updates and installs from a lockfile.

```json
{
	"config": {
		"policy": {
			"wp-org-closed": {
				"block": true,
				"audit": "fail",
				"block-scope": "all"
			}
		}
	}
}
```

Choose when to block a plugin with `block-scope`. Updates include dependency resolution during `require` and `remove`.

| `block-scope` | Composer 2.10.3 blocks | Composer 2.11.4 blocks |
| --- | --- | --- |
| Omitted | Updates | Updates |
| `"install"` | Updates | Locked installs |
| `"all"` | Updates | Updates and locked installs |

To allow one plugin while keeping audit reports, add an exception inside `wp-org-closed`. Replace the sample slug and record why you accept the exception.

```json
{
	"ignore": {
		"wp-plugin/example": {
			"on-audit": false,
			"reason": "Reviewed the closure with the plugin maintainer."
		}
	}
}
```

The exception applies to future closures of the same slug. Review it after the plugin reopens.

By default, Composer can continue an update or install when a policy source is unreachable. Audits fail by default in that case. Set `config.policy.ignore-unreachable` to `false` to require reachable sources for all operations.

## Turn off closure checks

Remove `wp-org-closed` from `config.policy` or set it to `false`. This leaves other project policies in place.

To exclude only WP Sec Adv as a source, add `"filter": {"wp-org-closed": false}` to its repository entry. Setting that value to `true` alone cannot activate the policy. Leave your advisory, malware, and abandoned package settings in place.

For older Composer clients or checks based on arbitrary distribution URLs, see [wp-org-closed-plugin](https://github.com/typisttech/wp-org-closed-plugin).
