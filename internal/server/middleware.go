package server

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/victor141516/Nestrr/internal/auth"
	"github.com/victor141516/Nestrr/internal/store"
)

type contextKey struct{}

// session is who makes a request: a user, or the administrator in the name of
// a user.
type session struct {
	auth.Claims
	store.User
}

// actor returns the person behind the session, whom actions are attributed to.
func (s session) actor() int64 { return cmp.Or(s.ActorAdminID, s.User.ID) }

func sessionOf(r *http.Request) session {
	current, _ := r.Context().Value(contextKey{}).(session)
	return current
}

func withSession(r *http.Request, current session) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), contextKey{}, current))
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer ")
		if !ok {
			problem(w, http.StatusUnauthorized, "authentication_required", "A valid bearer access token is required.")
			return
		}
		claims, err := s.Auth.Parse(token)
		if err != nil {
			problem(w, http.StatusUnauthorized, "invalid_token", "The access token is invalid or expired.")
			return
		}
		user, err := s.Store.UserByID(r.Context(), claims.UserID)
		if err != nil {
			s.fail(w, r, err, on(store.ErrNotFound, http.StatusUnauthorized, "invalid_token", "The access token is invalid or expired."))
			return
		}
		next.ServeHTTP(w, withSession(r, session{Claims: claims, User: user}))
	})
}

func (s *Server) adminOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if current := sessionOf(r); !current.Claims.IsAdmin && current.ActorAdminID == 0 {
			problem(w, http.StatusForbidden, "administrator_required", "Administrator access is required.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		s.Log.Info("http request", "method", r.Method, "path", r.URL.Path, "status", ww.Status(), "bytes", ww.BytesWritten(), "durationMs", time.Since(start).Milliseconds(), "requestId", middleware.GetReqID(r.Context()))
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: https://image.tmdb.org; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-src 'self' "+origin(s.Config.PlarrHost)+"; connect-src 'self' "+origin(s.Config.PlarrHost))
		next.ServeHTTP(w, r)
	})
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := r.Header.Get("Origin")
		if o != "" && strings.EqualFold(strings.TrimRight(o, "/"), s.Config.PublicOrigin) {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Vary", "Origin")
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func origin(v string) string {
	u, err := url.Parse(v)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
