package tasks

import (
	"context"
	"fmt"
)

func (m *Module) Write(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "create_task":
		userID := int64(args["user_id"].(float64))
		name, _ := args["name"].(string)
		deadline, _ := args["deadline"].(string)
		description, _ := args["description"].(string)
		id, err := m.repo.Create(ctx, userID, name, deadline, description)
		if err != nil {
			return nil, fmt.Errorf("create_task: %w", err)
		}
		m.logger.Info("Tarea creada", "id", id, "user_id", userID, "name", name)
		return map[string]any{"ok": true, "id": id, "name": name, "user_id": userID, "deadline": deadline}, nil

	case "update_task_status":
		id := int64(args["id"].(float64))
		status, _ := args["status"].(string)
		if err := m.repo.UpdateStatus(ctx, id, status); err != nil {
			return nil, fmt.Errorf("update_task_status: %w", err)
		}
		return map[string]any{"ok": true, "id": id, "status": status}, nil

	case "delete_task":
		id := int64(args["id"].(float64))
		if err := m.repo.Delete(ctx, id); err != nil {
			return nil, fmt.Errorf("delete_task: %w", err)
		}
		return map[string]any{"ok": true, "id": id}, nil
	}
	return nil, fmt.Errorf("tasks: herramienta desconocida %q", tool)
}
