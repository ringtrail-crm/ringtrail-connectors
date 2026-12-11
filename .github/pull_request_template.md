<!-- A new connector or an update. CI runs the checks below; we review the rest. -->

**Connector:** connectors/<id> — new / update from <old version> to <new version>

- [ ] `ringtrail-connect test connectors/<id>` passes, with no warning left unexplained
- [ ] The manifest and samples follow the service's public documentation (link it here):
- [ ] Samples use made-up names, numbers and ids; no real person's data, no real keys
- [ ] `signed/<id>-<version>.rtcs` is signed with my key in makers.yml, and the old one is removed
- [ ] guide.md says how to set it up, what it asks for and what it reaches

**What changed, and why** (for an update):
