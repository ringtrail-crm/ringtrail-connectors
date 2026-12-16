module secret-compliments

go 1.25

require github.com/ringtrail-crm/ringtrail-connectors/sdk/go v0.0.0-00010101000000-000000000000

// In this repository a connector builds with the SDK beside it, at the same commit.
replace github.com/ringtrail-crm/ringtrail-connectors/sdk/go => ../../sdk/go
