module example.org/vereinos-beispiel

go 1.27

require vereinos.org/vereinos/sdk v0.0.0-00010101000000-000000000000

// Inside the VereinOS repository the template builds against its own SDK.
// In a copy, replace this line by a version: go get vereinos.org/vereinos/sdk@v1.202612.0
// (@main only for unreleased changes; the import list in loans.go and its
// test need it until the next SDK version).
replace vereinos.org/vereinos/sdk => ../../sdk
