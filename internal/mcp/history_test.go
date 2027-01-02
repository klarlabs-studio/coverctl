package mcp

import (
	"context"
	"testing"
)

// The configured history reaches check, which the ratchet compares with.
func TestHandleCheck_PassesTheHistory(t *testing.T) {
	svc := &mockService{}
	server := New(svc, DefaultConfig(), "test")
	if _, err := server.handleCheck(context.Background(), CheckInput{Ratchet: true}); err != nil {
		t.Fatal(err)
	}
	if svc.checkOpts.HistoryStore == nil || svc.enforceGatesOpts.HistoryStore == nil {
		t.Fatal("no history store")
	}
}
