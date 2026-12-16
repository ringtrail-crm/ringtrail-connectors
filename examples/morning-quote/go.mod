module morning-quote

go 1.25

require github.com/ringtrail-crm/ringtrail-connectors/sdk/go v0.0.0-00010101000000-000000000000

// In this repository an example builds with the SDK beside it. A new extension
// (ringtrail-connect new --go <id>) gets the published SDK instead.
replace github.com/ringtrail-crm/ringtrail-connectors/sdk/go => ../../sdk/go
