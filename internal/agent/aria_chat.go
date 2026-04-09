// Package agent — aria_chat.go implementa el loop de conversación del agente.
//
// Responsabilidades:
//   - Chat / ChatWithMessenger: punto de entrada de mensajes
//   - getSession: recupera o crea la sesión LLM para un usuario
//   - buildPrompt: compone el system prompt desde core + memoria + módulos
//   - execute: dispatcher interno hacia el registry
//   - detectPersonaSwitch: cambia la persona activa del agente
package agent

import (
	"context"
	"fmt"
	"strings"

	agentllm "fito/internal/agent/llm"
)

// Chat envía un mensaje al LLM, ejecuta el loop de function calling
// y retorna la respuesta de texto final.
func (a *Aria) Chat(ctx context.Context, userID, message string) (string, error) {
	return a.ChatWithMessenger(ctx, userID, message, nil)
}

// ChatWithMessenger permite inyectar un Messenger específico para esta sesión.
func (a *Aria) ChatWithMessenger(ctx context.Context, userID, message string, m Messenger) (string, error) {
	a.logger.Info("Mensaje recibido", "user", userID, "msg_len", len(message))
	if m == nil {
		m = a.messenger
	}
	ctx = ctxWithUserID(ctx, userID)

	if newPersona, personaName, switched := detectPersonaSwitch(message); switched {
		a.personaMu.Lock()
		a.userPersonas[userID] = newPersona
		a.personaMu.Unlock()
		a.sessions.Delete(userID)
		return fmt.Sprintf("Modo %s activado.", personaName), nil
	}

	session, err := a.getSession(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("obteniendo sesión: %w", err)
	}

	text, calls, err := session.Send(ctx, message)
	if err != nil {
		a.logger.Error("Fallo en LLM Send", "err", err)
		return "", fmt.Errorf("LLM send: %w", err)
	}

	// Loop de function calling — máximo 5 iteraciones.
	for i := 0; i < 5 && len(calls) > 0; i++ {
		a.logger.Info("Ejecutando herramientas", "cantidad", len(calls))
		results, execErr := a.executor.Execute(ctx, calls, a.execute)
		if execErr != nil {
			return "", fmt.Errorf("ejecución de tools: %w", execErr)
		}
		text, calls, err = session.SendToolResults(ctx, results)
		if err != nil {
			return "", fmt.Errorf("tool results al LLM: %w", err)
		}
	}

	if text == "" {
		return "No pude generar una respuesta. Intentá reformular tu pregunta.", nil
	}
	a.logger.Info("Respuesta generada", "user", userID, "resp_len", len(text))
	return text, nil
}

// getSession recupera o crea la sesión LLM para un usuario.
// Construye el prompt combinando: core + memoria + PromptSection de cada módulo.
func (a *Aria) getSession(ctx context.Context, userID string) (agentllm.Session, error) {
	a.personaMu.RLock()
	persona := a.userPersonas[userID]
	a.personaMu.RUnlock()

	prompt := a.buildPrompt(ctx, userID, persona)
	return a.sessions.GetOrCreate(ctx, userID, a.llm, prompt, a.registry.Tools())
}

// buildPrompt construye el system prompt combinando tres capas:
//  1. Core del agente (persona, fecha, formato)
//  2. Memoria del usuario (perfil, memorias, aliases)
//  3. PromptSection de cada módulo DataReader (Gen2) o DataPort (Gen1)
func (a *Aria) buildPrompt(ctx context.Context, userID string, persona Persona) string {
	var b strings.Builder
	b.Grow(4000)

	b.WriteString(buildCorePrompt(persona))

	if a.memory != nil {
		b.WriteString(buildMemorySection(ctx, a.memory, userID))
	}

	for _, m := range a.modules {
		var section string
		if r, ok := m.(DataReader); ok {
			section = r.PromptSection(ctx, userID)
		} else if p, ok := m.(DataPort); ok {
			section = p.PromptSection(ctx, userID)
		}
		if section != "" {
			b.WriteString(section)
			b.WriteString("\n")
		}
	}

	return b.String()
}

// execute es el dispatcher interno — el registry rutea al módulo correcto.
// Para write tools, intercepta el campo "_undo" del resultado y lo persiste
// en el operations log antes de retornar el resultado limpio al LLM.
func (a *Aria) execute(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	a.logger.Debug("Ejecutando tool", "name", name, "args", fmt.Sprintf("%v", args))
	result, err := a.registry.Execute(ctx, name, args)
	if err != nil {
		return result, err
	}
	a.logger.Debug("Tool result", "name", name, "result", fmt.Sprintf("%v", result))

	// Interceptar _undo solo en write tools con opsLog disponible.
	// Los undo tools (undo_waste, undo_add_debt, etc.) no incluyen _undo en su resultado,
	// así se evita registrar la reversión y no hay riesgo de loop infinito.
	if a.opsLog != nil && a.registry.IsWriteTool(name) {
		if undoMeta, ok := result["_undo"].(map[string]any); ok {
			delete(result, "_undo") // eliminar antes de enviar al LLM
			userID := UserIDFromCtx(ctx)
			desc, _ := undoMeta["description"].(string)
			undoTool, _ := undoMeta["tool"].(string)
			undoArgs, _ := undoMeta["args"].(map[string]any)
			// Best-effort: si falla el log, la operación ya fue ejecutada.
			if logErr := a.opsLog.SaveAgentOperation(ctx, userID, "write", desc, undoTool, undoArgs); logErr != nil {
				a.logger.Warn("No se pudo guardar operación en opslog", "tool", name, "err", logErr)
			}
		}
	}

	return result, nil
}

// ── Persona ─────────────────────────────────────────────────────────────────────

func detectPersonaSwitch(message string) (Persona, string, bool) {
	lower := strings.ToLower(strings.TrimSpace(message))
	switch {
	case lower == "modo admin" || strings.HasPrefix(lower, "modo admin ") ||
		lower == "/admin" || strings.HasPrefix(lower, "/admin "):
		return PersonaAdmin, "admin", true
	case lower == "modo persona" || strings.HasPrefix(lower, "modo persona ") ||
		lower == "modo asistente" || strings.HasPrefix(lower, "modo asistente "):
		return PersonaBusiness, "negocio", true
	}
	return 0, "", false
}
