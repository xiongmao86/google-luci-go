<!--
The changelog is divided by version tags (e.g. `__RELEASE__: 1`) into sections.
 * The top section without a tag contains unreleased/unannounced changes.
 * The section under the first version tag contains the newest changes. Users
   will be notified when there's a new release with a release number greater
   than what they have seen before.
 * The sections under the second onward version tags contain past changes.

Instructions:
 * Record features:
   1. Add a feature description to the unreleased section.
 * Announce features:
   1. Create a new release section at the top.
   2. Move feature descriptions from the unreleased section to the new release
      section.

Design decisions:
 * The version number is incremental so we won't repeatedly show the changelog
   after rolling back a release.
 * We do not use the AppEngine version string (i.e. `VERSION`) because
   * there might be releases without user facing features, and
   * it's hard to annotate sections with AppEngine versions since we don't know
     the AppEngine version at coding time.
-->

<!-- __RELEASE__: 1 -->
## 2023-09-20
 * A brand new [project selector page](/ui/).
 * A changelog page.

<!-- __RELEASE__: 0 -->
## 2023-09-12
 * A lot of things happened.
