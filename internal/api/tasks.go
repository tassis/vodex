package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/export"
)

type submitInput struct {
	Vodex string `header:"X-Vodex" required:"true" enum:"1" doc:"Required for state-changing requests"`
	Body  struct {
		URL  string `json:"url" minLength:"1" maxLength:"4096" doc:"YouTube video URL"`
		Mode string `json:"mode,omitempty" default:"auto" enum:"auto,audio,subs"`
	}
}

type taskInput struct {
	ID int64 `path:"id" minimum:"1"`
}

type taskStatus struct {
	domain.Task
	StatusURL string `json:"statusUrl"`
	HTMLURL   string `json:"htmlUrl,omitempty"`
}

type taskResponse struct {
	Body taskStatus
}

type acceptedTask struct {
	Location string `header:"Location"`
	Body     taskStatus
}

type htmlResponse struct {
	ContentType string `header:"Content-Type"`
	Disposition string `header:"Content-Disposition"`
	Policy      string `header:"Content-Security-Policy"`
	NoSniff     string `header:"X-Content-Type-Options"`
	Body        []byte
}

func status(t domain.Task) taskStatus {
	out := taskStatus{Task: t, StatusURL: fmt.Sprintf("/api/tasks/%d", t.TaskID)}
	if t.State == "done" && t.EventCount > 0 {
		out.HTMLURL = out.StatusURL + "/guide.html"
	}
	return out
}

func taskError(err error) error {
	switch {
	case errors.Is(err, domain.ErrTaskNotFound), errors.Is(err, domain.ErrGuideNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, domain.ErrTaskInput):
		return huma.Error400BadRequest(err.Error())
	default:
		return huma.Error500InternalServerError(locale.API.TaskFailed)
	}
}

func registerTasks(m chi.Router, s TaskService, authenticated bool) {
	cfg := huma.DefaultConfig("vodex Tasks", "1.0.0")
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil
	if authenticated {
		cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
			"basicAuth": {Type: "http", Scheme: "basic"},
			"taskKey":   {Type: "http", Scheme: "bearer", Description: "Generate with vodex api-key generate"},
		}
		cfg.Security = []map[string][]string{{"taskKey": {}}, {"basicAuth": {}}}
	}
	api := humachi.New(m, cfg)
	huma.Register(api, huma.Operation{
		Method: http.MethodPost, Path: "/api/tasks", OperationID: "submit-task",
		Summary: "Queue a YouTube archive for transcription and analysis", DefaultStatus: http.StatusAccepted,
		MaxBodyBytes: 16 << 10, Errors: []int{400, 403, 422, 500},
	}, func(ctx context.Context, in *submitInput) (*acceptedTask, error) {
		t, err := s.SubmitTask(ctx, in.Body.URL, in.Body.Mode)
		if err != nil {
			return nil, taskError(err)
		}
		out := status(t)
		return &acceptedTask{Location: out.StatusURL, Body: out}, nil
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: "/api/tasks/{id}", OperationID: "get-task",
		Summary: "Get task progress and download links", Errors: []int{404, 500},
	}, func(ctx context.Context, in *taskInput) (*taskResponse, error) {
		t, err := s.Task(ctx, in.ID)
		if err != nil {
			return nil, taskError(err)
		}
		return &taskResponse{Body: status(t)}, nil
	})
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: "/api/tasks/{id}/guide.html", OperationID: "download-task-guide",
		Summary: "Download the first completed analysis as HTML", Errors: []int{404, 409, 500},
		Responses: map[string]*huma.Response{
			"200": {Description: "HTML timeline", Content: map[string]*huma.MediaType{"text/html": {Schema: &huma.Schema{Type: "string"}}}},
		},
	}, func(ctx context.Context, in *taskInput) (*htmlResponse, error) {
		t, err := s.Task(ctx, in.ID)
		if err != nil {
			return nil, taskError(err)
		}
		if t.State != "done" {
			return nil, huma.Error409Conflict(locale.API.TaskNotReady)
		}
		record, err := s.Guide(ctx, t.AnalysisID)
		if err != nil {
			return nil, taskError(err)
		}
		doc, err := export.RenderGuide(record, "", "", "")
		if errors.Is(err, export.ErrEmptyGuide) {
			return nil, huma.Error404NotFound(err.Error())
		}
		if err != nil {
			return nil, taskError(err)
		}
		return &htmlResponse{Body: doc.Body, ContentType: "text/html; charset=utf-8",
			Disposition: fmt.Sprintf("attachment; filename=%q", doc.Filename),
			Policy:      doc.Policy, NoSniff: "nosniff"}, nil
	})
}
