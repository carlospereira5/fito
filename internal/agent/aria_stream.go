// Package agent — aria_stream.go implementa el modo streaming del chat.
package agent

import (
	"context"
	"fmt"

	agentllm "aria/internal/agent/llm"
)

// ChatStream envía un mensaje al LLM y retorna un canal de eventos de streaming.
func (a *Aria) ChatStream(ctx context.Context, userID, message string) (<-chan agentllm.StreamEvent, error) {
	a.logger.Info("Mensaje recibido (stream)", "user", userID, "msg_len", len(message))

	ctx = ctxWithUserID(ctx, userID)
	session, err := a.getSession(ctx, userID)
	if err != nil {
		return nil, err
	}

	out := make(chan agentllm.StreamEvent, 100)

	go func() {
		defer close(out)

		events, err := session.Stream(ctx, message)
		if err != nil {
			out <- agentllm.StreamEvent{Error: err}
			return
		}

		for i := 0; i < 5; i++ {
			var pendingCalls []agentllm.ToolCall

			for ev := range events {
				if ev.Error != nil {
					out <- ev
					return
				}
				if ev.Text != "" {
					out <- ev
				}
				if len(ev.ToolCalls) > 0 {
					pendingCalls = ev.ToolCalls
				}
				if ev.Done {
					break
				}
			}

			if len(pendingCalls) == 0 {
				out <- agentllm.StreamEvent{Done: true}
				return
			}

			a.logger.Info("Ejecutando herramientas (stream)", "cantidad", len(pendingCalls))
			results, err := a.executor.Execute(ctx, pendingCalls, a.execute)
			if err != nil {
				out <- agentllm.StreamEvent{Error: fmt.Errorf("tool execution: %w", err)}
				return
			}

			events, err = session.StreamToolResults(ctx, results)
			if err != nil {
				out <- agentllm.StreamEvent{Error: err}
				return
			}
		}

		out <- agentllm.StreamEvent{Done: true}
	}()

	return out, nil
}
