package internal

import (
	"Altyn/projectOne/internal/api"
	"Altyn/projectOne/internal/todos"
	"Altyn/projectOne/internal/ui"
	"context"
	"log"
	"net/http"
	"time"
)

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func NewRouter(cfg *api.ApiConfig) *http.ServeMux {
	mux := http.NewServeMux()
	ui.NewHandler(cfg).RegisterRoutes(mux)

	mux.Handle("POST /api/todo", todos.CreateTODO(cfg))
	log.Println(`Mapped "POST /api/todo" -> CreateTODO `)

	mux.Handle("GET /api/todo", todos.GetAllTodo(cfg))
	log.Println(`Mapped "GET /api/todo" -> GetAllTodo`)

	mux.Handle("GET /api/todo/{name}", todos.GetTodoByName(cfg))
	log.Println(`Mapped "GET /api/todo/{name}" -> GetTodoByName`)

	mux.Handle("PUT /api/todo", todos.UpdateTaskHandler(cfg))
	log.Println(`Mapped "PUT /api/todo" -> UpdateTaskHandler`)

	mux.Handle("DELETE /api/todo/{id}", todos.DeleteTaskHandler(cfg))
	log.Println(`Mapped "DELETE /api/todo/{id}" -> DeleteTaskHandler`)

	mux.Handle("POST /api/user", todos.CreateUser(cfg.Db))
	log.Println(`Mapped "POST /api/user" -> CreateUser`)

	mux.Handle("PUT /api/user", todos.UpdateUser(cfg.Db, cfg.SecretKey))
	log.Println(`Mapped "PUT /api/user" -> UpdateUser`)

	mux.Handle("DELETE /api/user", todos.DeleteUser(cfg))
	log.Println(`Mapped "DELETE /api/user" -> DeleteUser`)

	mux.Handle("POST /api/login", todos.LoginUserHandler(cfg))
	log.Println(`Mapped "POST /api/login" -> LoginUserHandler`)

	return mux
}

func TimeOutContext(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%v)", r.Method, r.URL.Path, rec.status, time.Since(start))
	})
}
