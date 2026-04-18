package tasks

import (
	"context"
	"fmt"
)

func (m *Module) Read(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	switch tool {
	case "get_all_tasks":
		tasks, err := m.repo.GetAll(ctx)
		if err != nil {
			return nil, fmt.Errorf("get_all_tasks: %w", err)
		}
		return map[string]any{"tasks": marshalTasks(tasks), "total": len(tasks)}, nil

	case "get_task_by_id":
		id := int64(args["id"].(float64))
		t, err := m.repo.GetByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("get_task_by_id: %w", err)
		}
		return marshalTask(t), nil

	case "get_tasks_by_user":
		userID := int64(args["user_id"].(float64))
		tasks, err := m.repo.GetByUser(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("get_tasks_by_user: %w", err)
		}
		return map[string]any{"tasks": marshalTasks(tasks), "total": len(tasks)}, nil
	}
	return nil, fmt.Errorf("tasks: herramienta desconocida %q", tool)
}
