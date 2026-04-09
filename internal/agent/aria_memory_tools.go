// Package agent — aria_memory_tools.go registra y ejecuta las tools de memoria core.
//
// Estas tools son responsabilidad del agente, no de ningún módulo:
//   - remember: guarda datos del usuario para futuras sesiones
//   - save_product_alias: persiste atajos de nombres de productos
package agent

import (
	"context"
	"fmt"
	"strings"

	agentllm "aria/internal/agent/llm"
)

// registerCoreTools registra las tools que son responsabilidad del agente,
// no de ningún módulo: memoria, aliases, sesión, reversión de operaciones.
func (a *Aria) registerCoreTools() {
	s := func(name, desc string) agentllm.ParamDef {
		return agentllm.ParamDef{Name: name, Type: "string", Description: desc}
	}
	n := func(name, desc string) agentllm.ParamDef {
		return agentllm.ParamDef{Name: name, Type: "number", Description: desc}
	}

	a.registry.Register(agentllm.ToolDef{
		Name: "remember",
		Description: "Guarda un dato importante sobre este usuario para recordarlo en futuras sesiones. " +
			"Usala cuando el usuario revela preferencias, hábitos, horarios o info relevante.",
		Parameters: []agentllm.ParamDef{s("contenido", "Dato a recordar sobre el usuario")},
		Required:   []string{"contenido"},
	}, a.handleRemember)

	a.registry.Register(agentllm.ToolDef{
		Name:        "list_memories",
		Description: "Lista todas las memorias guardadas sobre el usuario actual, con sus IDs.",
	}, a.handleListMemories)

	a.registry.Register(agentllm.ToolDef{
		Name:        "update_memory",
		Description: "Actualiza el contenido de una memoria existente identificada por su ID.",
		Parameters: []agentllm.ParamDef{
			n("id", "ID de la memoria a actualizar"),
			s("contenido", "Nuevo contenido para la memoria"),
		},
		Required: []string{"id", "contenido"},
	}, a.handleUpdateMemory)

	a.registry.Register(agentllm.ToolDef{
		Name:        "delete_memory",
		Description: "Elimina una memoria guardada por su ID.",
		Parameters:  []agentllm.ParamDef{n("id", "ID de la memoria a eliminar")},
		Required:    []string{"id"},
	}, a.handleDeleteMemory)

	a.registry.Register(agentllm.ToolDef{
		Name: "save_product_alias",
		Description: "Guarda un atajo que este usuario usa para un producto. " +
			"Llamá esta tool INMEDIATAMENTE cuando resolvés un nombre coloquial a un producto real.",
		Parameters: []agentllm.ParamDef{
			s("alias", "Término coloquial usado por el usuario"),
			s("item_id", "ID del producto"),
			s("nombre_canonico", "Nombre oficial del producto"),
		},
		Required: []string{"alias", "item_id", "nombre_canonico"},
	}, a.handleSaveProductAlias)

	a.registerOpsTools()
}

func (a *Aria) handleListMemories(ctx context.Context, _ map[string]any) (map[string]any, error) {
	userID := UserIDFromCtx(ctx)
	mems, err := a.memory.GetUserMemories(ctx, userID)
	if err != nil {
		return nil, err
	}
	type memItem struct {
		ID      int64  `json:"id"`
		Content string `json:"contenido"`
	}
	items := make([]memItem, 0, len(mems))
	for _, m := range mems {
		items = append(items, memItem{ID: m.ID, Content: m.Content})
	}
	return map[string]any{"memorias": items, "total": len(items)}, nil
}

func (a *Aria) handleUpdateMemory(ctx context.Context, args map[string]any) (map[string]any, error) {
	userID := UserIDFromCtx(ctx)
	id := Int64Arg(args, "id")
	content := StrArg(args, "contenido")
	if id <= 0 || content == "" {
		return map[string]any{"error": "id y contenido son requeridos"}, nil
	}
	if err := a.memory.UpdateMemory(ctx, userID, id, content); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "id": id, "mensaje": "Memoria actualizada."}, nil
}

func (a *Aria) handleDeleteMemory(ctx context.Context, args map[string]any) (map[string]any, error) {
	userID := UserIDFromCtx(ctx)
	id := Int64Arg(args, "id")
	if id <= 0 {
		return map[string]any{"error": "id es requerido"}, nil
	}
	if err := a.memory.DeleteMemory(ctx, userID, id); err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "id": id, "mensaje": "Memoria eliminada."}, nil
}

func (a *Aria) handleRemember(ctx context.Context, args map[string]any) (map[string]any, error) {
	userID := UserIDFromCtx(ctx)
	content := StrArg(args, "contenido")
	if content == "" {
		return map[string]any{"error": "contenido vacío"}, nil
	}
	id, err := a.memory.SaveMemory(ctx, userID, content)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "id": id, "mensaje": "✅ Recordado"}, nil
}

func (a *Aria) handleSaveProductAlias(ctx context.Context, args map[string]any) (map[string]any, error) {
	userID := UserIDFromCtx(ctx)
	alias := strings.ToLower(strings.TrimSpace(StrArg(args, "alias")))
	itemID := StrArg(args, "item_id")
	canonical := StrArg(args, "nombre_canonico")

	if alias == "" || itemID == "" {
		return map[string]any{"error": "alias e item_id son requeridos"}, nil
	}
	if err := a.memory.SaveAlias(ctx, userID, "product", itemID, canonical, alias); err != nil {
		return nil, err
	}
	return map[string]any{
		"ok":       true,
		"alias":    alias,
		"producto": canonical,
		"mensaje":  fmt.Sprintf("✅ Guardado: '%s' → %s", alias, canonical),
	}, nil
}
