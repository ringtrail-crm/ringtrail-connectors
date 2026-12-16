# Signed packages

Each maker's connector, signed with their key: `<id>-<version>.rtcs`, as `ringtrail-connect sign`
names it, one per connector (remove the old one when you sign an update). The README at the top says how.

Ringtrail's own connectors aren't here: Ringtrail signs each when it releases it, and its package goes on
the release (`<id>/v<version>`), never in a commit.
