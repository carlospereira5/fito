// Package shifts — módulo de turnos (read-only, mirror de Loyverse).
package shifts

import (
	"context"
	"fmt"

	charm "github.com/charmbracelet/log"

	"fito/internal/agent"
)

// Module provee consultas de turnos directamente desde el mirror SQLite.
type Module struct {
	db     agent.PortDB
	logger *charm.Logger
}

func New() *Module { return &Module{} }

func (m *Module) Name() string     { return "shifts" }
func (m *Module) Schema() []string { return nil }

func (m *Module) Init(deps agent.PortDeps) error {
	m.db = deps.DB
	m.logger = deps.Logger
	return nil
}

func (m *Module) PromptSection(_ context.Context, _ string) string { return "" }

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "get_shifts":
		sinceRaw, _ := args["since"].(string)
		untilRaw, _ := args["until"].(string)
		since, until, err := toUTCBounds(sinceRaw, untilRaw)
		if err != nil {
			return nil, fmt.Errorf("shifts: %w", err)
		}
		return m.queryShifts(ctx, since, until)

	case "get_shift_detail":
		shiftID, _ := args["shift_id"].(string)
		return m.queryShiftDetail(ctx, shiftID)

	case "list_shift_payments":
		shiftID, _ := args["shift_id"].(string)
		return m.queryShiftPayments(ctx, shiftID)
	}
	return nil, fmt.Errorf("shifts: herramienta desconocida %q", tool)
}
