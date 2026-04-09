// Package agent — aria_operations_tools.go registra la tool de reversión de operaciones.
//
// revert_last_action deshace la última operación de escritura del usuario
// ejecutando la tool de undo que fue registrada en el operations log.
// Diseñado para recuperarse cuando el auto-resolve de nombre eligió un producto incorrecto.
package agent

import (
	"context"
	"encoding/json"
	"fmt"

	agentllm "aria/internal/agent/llm"
)

// registerOpsTools registra las tools del log de operaciones.
// Llamado desde registerCoreTools — separado para mantener archivos bajo 200 líneas.
func (a *Aria) registerOpsTools() {
	a.registry.Register(agentllm.ToolDef{
		Name: "revert_last_action",
		Description: "Revierte la última operación de escritura realizada. " +
			"Usar cuando el producto auto-resuelto fue incorrecto u otra acción se realizó por error.",
		// Sin parámetros — siempre opera sobre la última operación del usuario actual.
	}, a.handleRevertLastAction)
}

func (a *Aria) handleRevertLastAction(ctx context.Context, _ map[string]any) (map[string]any, error) {
	if a.opsLog == nil {
		return map[string]any{"error": "sistema de reversión no disponible"}, nil
	}

	userID := UserIDFromCtx(ctx)
	op, err := a.opsLog.GetLastAgentOperation(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("revert: obtener operación: %w", err)
	}
	if op == nil {
		return map[string]any{"ok": false, "mensaje": "No hay operación reciente para revertir."}, nil
	}

	// Deserializar los argumentos guardados para la tool de undo.
	var undoArgs map[string]any
	if err := json.Unmarshal([]byte(op.UndoArgsJSON), &undoArgs); err != nil {
		return nil, fmt.Errorf("revert: parsear undo args: %w", err)
	}

	// Despachar la tool de undo usando el mismo registry que el agente usa para tool calls del LLM.
	// Esto garantiza que la reversión pasa por el mismo código que la operación original.
	if _, err := a.execute(ctx, op.UndoTool, undoArgs); err != nil {
		return nil, fmt.Errorf("revert: ejecutar %q: %w", op.UndoTool, err)
	}

	// Solo eliminar el registro si la reversión fue exitosa.
	if err := a.opsLog.DeleteAgentOperation(ctx, op.ID); err != nil {
		// No bloqueamos: la operación ya fue revertida. Loggear y seguir.
		a.logger.Warn("No se pudo eliminar el registro de operación revertida",
			"op_id", op.ID, "err", err)
	}

	return map[string]any{
		"ok":       true,
		"revertido": op.Description,
	}, nil
}
