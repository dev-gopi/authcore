package httptransport

import (
	"net/http"

	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

type StatusController struct{}

type statusResponse struct {
	Service string `json:"service"`
	Status  string `json:"status"`
}

func NewStatusController() StatusController {
	return StatusController{}
}

// Routes returns the HTTP routes owned by the system module.
func (c StatusController) Routes() []httpserver.Route {
	return []httpserver.Route{
		{
			Method:  http.MethodGet,
			Pattern: "/{$}",
			Handler: http.HandlerFunc(c.GetStatus),
		},
	}
}

// GetStatus returns basic API service information.
func (c StatusController) GetStatus(
	w http.ResponseWriter,
	_ *http.Request,
) {
	if err := httpserver.WriteJSON(w, http.StatusOK, statusResponse{
		Service: "authcore-api",
		Status:  "running",
	}); err != nil {
		// The response may already be partially written.
		// Do not attempt to send a second HTTP response.
		return
	}
}
