package mcp

import (
	"context"
	"fmt"

	"github.com/vereinos/vereinos/core/internal/store"
)

// Export is what the access report (Art. 15 GDPR) shows of the gateway:
// the connections of the account, without any token or its hash.
type Export struct {
	Connections []Connection `json:"connections"`
}

// Counts implements dataexport.Counted.
func (e Export) Counts() map[string]int {
	return map[string]int{"mcp_connections": len(e.Connections)}
}

// ExportOf returns the connections of accountID for the access report.
func ExportOf(ctx context.Context, st *store.Store, accountID string) (Export, error) {
	cs, err := Connections(ctx, st.DB(), accountID)
	if err != nil {
		return Export{}, fmt.Errorf("mcp: export: %w", err)
	}
	return Export{Connections: cs}, nil
}
