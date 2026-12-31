# WP Sec Adv

WP Sec Adv publishes security advisories for WordPress core, plugins and themes so Composer can flag affected versions.

## Language

**Vulnerability**:
A security flaw that can affect more than one WordPress component. Wordfence assigns a single vulnerability ID to the flaw across all affected components.

**Component**:
WordPress core, an individual plugin or an individual theme. A plugin and a theme with the same **slug** are distinct components.

**Slug**:
The short name that identifies a plugin or theme within its kind.

**Advisory**:
A notice describing which versions of one **component** are affected by a **vulnerability**. A vulnerability affecting two plugins gives rise to two advisories.

**Advisory ID**:
An identifier unique within a component's published advisory array (the combiner rejects duplicate IDs in that array), not necessarily across components.
Wordfence advisory IDs include the source vulnerability ID and slug, but not the component kind.
A plugin and theme with the same slug affected by the same Wordfence vulnerability can therefore share an advisory ID.
Consumers comparing advisories across components must also retain component identity.

**Source**:
A provider of vulnerability reports, such as Wordfence. Different sources can report the same **vulnerability** under different identifiers.

**Vulnerability feed**:
A collection of **vulnerability** reports published by a **source**. A single report can give rise to an **advisory** for each affected **component**.

**Closed plugin**:
A plugin that WordPress.org reports as closed, including a disabled plugin. Closure alone establishes neither a **vulnerability** nor the presence of malware.

**Closure candidate**:
A plugin **slug** to check with WordPress.org. A candidate can be open, closed, or have an unknown status.

**Closure observation**:
A confirmation from WordPress.org that a plugin is closed. An inconclusive check leaves the last observation in effect until WordPress.org confirms that the plugin has reopened.
