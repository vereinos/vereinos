package dataexport

import (
	"encoding/json"

	"vereinos.org/vereinos/core/internal/records"
)

// sectionRecords names the records of records.Core each section shows in
// the report.
var sectionRecords = map[string][]string{
	"inbox":                  {"inbox_deliveries", "inbox_consents", "inbox_prompts"},
	"notifications":          {"notifications", "notification_mutes"},
	"push":                   {"push_subscriptions", "push_queue"},
	"calendar":               {"calendar_events", "calendar_feeds"},
	"desk":                   {"desk_tiles", "module_tiles", "export_wizard", "import_wizard", "import_list_wizard"},
	"counters":               {"module_counters"},
	"mcp":                    {"mcp_connections"},
	mailSection:              {"mail"},
	"department_memberships": {"department_memberships"},
	"groups":                 {"group_members"},
}

// mailSection is the part of the report on e-mail; it has no file, since
// the core keeps no sending log per person.
const mailSection = "email"

// baseRecords are the records the part "core" of the report shows.
var baseRecords = []string{"members", "accounts", "external_identities", "audit_log"}

// recordsOf returns the records of records.Core with the given IDs.
func recordsOf(ids []string) *records.Doc {
	out := &records.Doc{Contract: records.Core.Contract, Module: records.Core.Module, TOMs: records.Core.TOMs}
	for _, id := range ids {
		for _, r := range records.Core.Records {
			if r.ID == id {
				out.Records = append(out.Records, r)
			}
		}
	}
	return out
}

// reportRecords are the records of records.Core the report covers, in
// their order: the base records and those of the sections. The others
// (backups, member directory, …) belong to the record of processing
// activities only.
func reportRecords() *records.Doc {
	in := map[string]bool{}
	for _, id := range baseRecords {
		in[id] = true
	}
	for _, ids := range sectionRecords {
		for _, id := range ids {
			in[id] = true
		}
	}
	out := &records.Doc{Contract: records.Core.Contract, Module: records.Core.Module, TOMs: records.Core.TOMs}
	for _, r := range records.Core.Records {
		if in[r.ID] {
			out.Records = append(out.Records, r)
		}
	}
	return out
}

// coreRecordsJSON is core/records.json.
var coreRecordsJSON = func() []byte {
	b, err := json.MarshalIndent(reportRecords(), "", "  ")
	if err != nil {
		panic(err)
	}
	return b
}()
