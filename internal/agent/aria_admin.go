// Package agent — aria_admin.go stubs temporales para admin TUI.
// Estos métodos se migrarán al inventory port o a un admin port.
package agent

import (
	"context"
)

// ProcessInvoice — stub temporal. Signature matches admin TUI usage.
func (a *Aria) ProcessInvoice(_ context.Context, _ string, _ []byte, _ string) (string, error) {
	return "", nil
}

// BatchProcessInvoices — stub temporal.
func (a *Aria) BatchProcessInvoices(_ context.Context, _ string, _ chan<- inventory.BatchProgress) (*inventory.BatchResult, error) {
	return &inventory.BatchResult{}, nil
}

// GetPendingBatchDrafts — stub temporal.
func (a *Aria) GetPendingBatchDrafts(_ context.Context) ([]inventory.BatchDraft, error) {
	return nil, nil
}

// ConfirmBatchDraft — stub temporal.
func (a *Aria) ConfirmBatchDraft(_ context.Context, _ int64, _ int) error { return nil }

// CleanupConfirmedDrafts — stub temporal.
func (a *Aria) CleanupConfirmedDrafts(_ context.Context) error { return nil }
