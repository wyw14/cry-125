package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/wyw14/cry-125/internal/service"
)

func Router(app *service.App) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	router.Use(middleware.NoCache)
	sessions := newSessionHandler(app)
	state := newStateHandler(app)
	operations := newOperationHandler(app)
	router.Get("/healthz", state.health)
	router.Route("/api", func(api chi.Router) {
		api.Get("/caverns", state.caverns)
		api.MethodFunc(http.MethodGet, "/sessions", sessions.collection)
		api.MethodFunc(http.MethodPost, "/sessions", sessions.collection)
		api.Post("/sessions/{sessionID}/cancel", sessions.cancel)
		api.Get("/wellheads", state.wellheads)
		api.Get("/manifolds", state.manifolds)
		api.Get("/envelopes", state.envelopes)
		api.MethodFunc(http.MethodGet, "/vents", state.vents)
		api.MethodFunc(http.MethodPost, "/vents", state.vents)
		api.Get("/dryers", state.dryers)
		api.Post("/dryers/switch", operations.dryerSwitch)
		api.Post("/wellheads/alignments", operations.beginAlignment)
		api.Post("/wellheads/feedback", operations.feedback)
		api.Post("/wellheads/reversal", operations.reversal)
		api.Post("/caverns/soak", operations.soak)
		api.Post("/envelopes/quorum", operations.quorum)
	})
	return router
}
