package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Response struct {
	Error string `json:"error,omitempty"`
	Data  any    `json:"data,omitempty"`
}

type Task struct {
	ID        int64  `json:"id,string"`
	Title     string `json:"title"`
	Done      bool   `json:"done"`
	CreatedAt string `json:"createdAt"`
}

const maxBodySize = 32 << 10
const addr = ":3000"

var logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))

func main() {
	logger.LogAttrs(context.Background(), slog.LevelInfo, "Serviço sendo iniciado", slog.String("addr", addr))

	r := chi.NewMux()

	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)

	var db = map[int64]Task{}

	r.Group(func(r chi.Router) {
		r.Get("/todos/{id:[0-9]+}", handleGetTask(db))
		r.Get("/todos", handleListTask(db))
		r.Post("/todos", handlePostTask(db))
		r.Put("/todos/{id:[0-9]+}", handlePutTask(db))
		r.Delete("/todos/{id:[0-9]+}", handleDeleteTask(db))
	})

	server := &http.Server{
		Addr:         addr,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
		ErrorLog:     slog.NewLogLogger(slog.NewJSONHandler(os.Stdout, nil), slog.LevelError),
	}

	if err := server.ListenAndServe(); err != nil {
		panic(err)
	}

}

func handleGetTask(db map[int64]Task) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_id := chi.URLParam(r, "id")

		id, _ := strconv.ParseInt(_id, 10, 64)

		todo, ok := db[id]

		if !ok {
			SendJSON(w, Response{Error: "Not found"}, http.StatusNotFound)
			return
		}

		SendJSON(w, Response{Data: todo}, http.StatusOK)
	}

}

func handlePostTask(db map[int64]Task) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()

		r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)

		body, err := io.ReadAll(r.Body)
		if err != nil {
			var maxError *http.MaxBytesError
			if errors.As(err, &maxError) {
				SendJSON(w, Response{Error: "Body too large"}, http.StatusRequestEntityTooLarge)
				return
			}

			SendJSON(w, Response{Error: "Something went wrong"}, http.StatusInternalServerError)
			return
		}

		var task Task

		if err := json.Unmarshal(body, &task); err != nil {
			SendJSON(w, Response{Error: "Invalid body"}, http.StatusUnprocessableEntity)
			return
		}

		db[task.ID] = task

		SendJSON(w, Response{Data: task}, http.StatusCreated)
	}

}

func handlePutTask(db map[int64]Task) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		_id := chi.URLParam(r, "id")

		id, _ := strconv.ParseInt(_id, 10, 64)

		todo, ok := db[id]

		if !ok {
			SendJSON(w, Response{Error: "Not found"}, http.StatusNotFound)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)

		body, err := io.ReadAll(r.Body)
		if err != nil {
			var maxError *http.MaxBytesError
			if errors.As(err, &maxError) {
				SendJSON(w, Response{Error: "Body very large"}, http.StatusRequestEntityTooLarge)
				return
			}

			SendJSON(w, Response{Error: "Something went wrong"}, http.StatusInternalServerError)
			return
		}

		var task Task
		if err := json.Unmarshal(body, &task); err != nil {
			SendJSON(w, Response{Error: "Invalid body"}, http.StatusUnprocessableEntity)
			return
		}

		todo.Title = task.Title
		todo.Done = task.Done
		todo.CreatedAt = task.CreatedAt

		db[id] = todo

		SendJSON(w, Response{Data: todo}, http.StatusOK)
	}

}

func handleDeleteTask(db map[int64]Task) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_id := chi.URLParam(r, "id")

		id, _ := strconv.ParseInt(_id, 10, 64)

		_, ok := db[id]

		if !ok {
			SendJSON(w, Response{Error: "Not found"}, http.StatusNotFound)
			return
		}

		delete(db, id)
		w.WriteHeader(http.StatusNoContent)
	}

}

func handleListTask(db map[int64]Task) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")

		tasks := make([]Task, 0)

		for _, task := range db {
			if strings.Contains(strings.ToLower(task.Title), strings.ToLower(q)) {
				tasks = append(tasks, task)
			}

		}

		SendJSON(w, Response{Data: tasks}, http.StatusOK)
	}
}

func SendJSON(w http.ResponseWriter, resp Response, status int) {
	data, err := json.Marshal(resp)

	ctx := context.Background()

	if err != nil {
		logger.LogAttrs(ctx, slog.LevelError, "Erro ao fazer marshal da resposta", slog.Any("error", err))
		SendJSON(w, Response{Error: "Something went wrong"}, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(status)

	if _, err := w.Write(data); err != nil {
		logger.LogAttrs(ctx, slog.LevelError, "Erro ao escrever resposta em JSON", slog.Any("error", err))

		return
	}
}
