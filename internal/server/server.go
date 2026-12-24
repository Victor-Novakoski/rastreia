// Package server wires the HTTP routes.
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/redis/go-redis/v9"

	"github.com/Victor-Novakoski/rastreia/api"
	"github.com/Victor-Novakoski/rastreia/internal/auth"
	"github.com/Victor-Novakoski/rastreia/internal/delivery"
	"github.com/Victor-Novakoski/rastreia/internal/httpx"
	"github.com/Victor-Novakoski/rastreia/internal/push"
	"github.com/Victor-Novakoski/rastreia/internal/route"
	"github.com/Victor-Novakoski/rastreia/internal/user"
)

type Deps struct {
	Tokens     *auth.Tokens
	Auth       *auth.Handler
	Users      *user.Handler
	Deliveries *delivery.Handler
	Routes     *route.Handler
	// Live serves the WebSocket routes; nil leaves them out.
	Live *delivery.LiveHandler
	// Push serves the Web Push routes; nil (no VAPID key) leaves them out.
	Push    *push.Handler
	Ready   func(r *http.Request) error
	Options Options
}

type Options struct {
	Production  bool
	CORSOrigins []string
	TrustProxy  bool
	// ClientIPHeader is where the proxy puts the client IP; empty is
	// X-Forwarded-For.
	ClientIPHeader string
	// Redis shares the rate limits between API instances; nil counts in memory.
	Redis redis.UniversalClient
	// Requests per minute per IP. Zero uses the defaults.
	RateLimit         int
	LoginRateLimit    int
	TrackingRateLimit int
}

// New returns the API's router, which is also its http.Handler.
func New(d Deps) chi.Router {
	opts := d.Options
	if opts.RateLimit == 0 {
		opts.RateLimit = 120
	}
	if opts.LoginRateLimit == 0 {
		opts.LoginRateLimit = 10
	}
	if opts.TrackingRateLimit == 0 {
		opts.TrackingRateLimit = 30
	}

	r := chi.NewRouter()
	// Unknown routes and methods answer in the same JSON as every other error.
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpx.Error(w, http.StatusNotFound, "not found")
	})
	r.MethodNotAllowed(methodNotAllowed(r))
	r.Use(middleware.RequestID)
	if opts.TrustProxy {
		r.Use(trustedProxy(opts.ClientIPHeader))
	}
	r.Use(requestLog, recoverer)
	r.Use(securityHeaders(opts.Production), corsPolicy(opts.CORSOrigins))
	limit := func(name string, requests int) func(http.Handler) http.Handler {
		return rateLimit(opts.Redis, name, requests)
	}
	r.Use(limit("global", opts.RateLimit))
	// One limit for the page and its WebSocket: both answer whether a code exists.
	tracking := limit("tracking", opts.TrackingRateLimit)

	// WebSockets stay open, so they skip the request timeout below.
	if d.Live != nil {
		r.With(tracking).Get("/public/tracking/{code}/live", d.Live.Track)
		r.Get("/live/deliveries", d.Live.Panel)
	}

	r.Group(func(r chi.Router) {
		r.Use(middleware.Timeout(15 * time.Second))

		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			if err := d.Ready(r); err != nil {
				slog.Error("health", "err", err)
				httpx.Error(w, http.StatusServiceUnavailable, "dependency unavailable")
				return
			}
			httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
		})
		r.Get("/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/yaml")
			_, _ = w.Write(api.OpenAPI)
		})

		r.With(limit("login", opts.LoginRateLimit), d.Auth.RefuseForeignOrigin).Post("/auth/login", d.Auth.Login)
		r.With(limit("signup", opts.LoginRateLimit), d.Auth.RefuseForeignOrigin).Post("/auth/signup", d.Users.SignUp)
		r.With(limit("refresh", opts.LoginRateLimit)).Post("/auth/refresh", d.Auth.Refresh)
		r.With(limit("logout", opts.LoginRateLimit)).Post("/auth/logout", d.Auth.Logout)
		// Its own, tighter limit makes guessing tracking codes slow.
		r.With(tracking).Get("/public/tracking/{code}", d.Deliveries.Track)
		if d.Push != nil {
			r.Get("/public/push/key", d.Push.Key)
			r.With(tracking).Post("/public/tracking/{code}/push", d.Push.Subscribe)
			r.With(tracking).Delete("/public/tracking/{code}/push", d.Push.Unsubscribe)
		}

		r.With(d.Tokens.Authenticate).Get("/me", d.Users.Me)

		// Everything below is scoped to the caller's carrier: the services
		// filter by the carrier in the token and answer 404 for anything else.
		r.Group(func(r chi.Router) {
			r.Use(d.Tokens.Authenticate, auth.RequireRole(auth.RoleCarrier))

			r.Get("/summary", d.Deliveries.Summary)
			r.Get("/drivers", d.Users.ListDrivers)
			r.Post("/drivers", d.Users.CreateDriver)

			r.Get("/deliveries", d.Deliveries.List)
			r.Post("/deliveries", d.Deliveries.Create)
			r.Patch("/deliveries/{id}", d.Deliveries.Update)
		})

		// Drivers reach only their own deliveries here; the service answers 404
		// for anyone else's.
		r.Group(func(r chi.Router) {
			r.Use(d.Tokens.Authenticate, auth.RequireRole(auth.RoleCarrier, auth.RoleDriver))

			r.Get("/deliveries/{id}", d.Deliveries.Get)
			r.Get("/deliveries/{id}/events", d.Deliveries.ListEvents)
			r.Post("/deliveries/{id}/events", d.Deliveries.AddEvent)
		})

		r.Group(func(r chi.Router) {
			r.Use(d.Tokens.Authenticate, auth.RequireRole(auth.RoleDriver))

			r.Get("/me/deliveries", d.Deliveries.ListMine)
			r.Get("/me/route", d.Routes.Today)
			r.Post("/me/route/deliveries", d.Routes.Add)
			r.Delete("/me/route/deliveries/{id}", d.Routes.Remove)
			r.Put("/me/route/order", d.Routes.Reorder)
			r.Post("/me/route/optimize", d.Routes.Optimize)
		})
	})

	return r
}

// methodNotAllowed answers 405 with the methods the path does take in Allow,
// as chi's own handler does.
func methodNotAllowed(routes chi.Routes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		for _, m := range allowedMethods(routes, r.URL.Path) {
			w.Header().Add("Allow", m)
		}
		httpx.Error(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// allowedMethods lists the methods the API takes on a path; none means the
// path is not a route.
func allowedMethods(routes chi.Routes, path string) []string {
	var out []string
	for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if routes.Match(chi.NewRouteContext(), m, path) {
			out = append(out, m)
		}
	}
	return out
}
