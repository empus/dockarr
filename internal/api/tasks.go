package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/empus/dockarr/internal/tasks"
)

func (s *Server) registerTasks() {
	huma.Register(s.api, huma.Operation{
		OperationID: "get-task", Method: http.MethodGet, Path: "/api/tasks/{id}", Tags: []string{"tasks"},
		Summary: "Status of a background task", Security: secured, Errors: []int{404},
	}, func(ctx context.Context, in *struct {
		ID string `path:"id"`
	}) (*struct{ Body tasks.Info }, error) {
		info, ok := s.Tasks.Get(in.ID)
		if !ok {
			return nil, huma.Error404NotFound("task not found")
		}
		return &struct{ Body tasks.Info }{info}, nil
	})
}

// streamTask sends a task's output as "line" events (from the first line),
// then one "end" event with its final tasks.Info.
func (s *Server) streamTask(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.Tasks.Get(r.PathValue("id")); !ok {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	send := sse(w)
	info, _ := s.Tasks.Follow(r.Context(), r.PathValue("id"), func(line string) { send("line", line) })
	if r.Context().Err() == nil {
		send("end", info)
	}
}
