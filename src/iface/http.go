// Package iface exposes the simulator via a same-origin JSON API and the Vue UI.
package iface

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"time"

	"mcgrid/app"
	"mcgrid/domain"
)

//go:embed all:dist
var assets embed.FS

type handler func(*http.Request) (any, error)

func route(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		data, err := h(r)
		if err != nil {
			status := http.StatusBadRequest
			msg := err.Error()
			switch {
			case errors.Is(err, app.ErrMissing):
				status = 404
			case errors.Is(err, app.ErrRunning), errors.Is(err, app.ErrDuplicate):
				status = 409
			case errors.Is(err, app.ErrSave):
				status = 500
				msg = app.ErrSave.Error()
				log.Println(err)
			}
			w.WriteHeader(status)
			data = map[string]string{"error": msg}
		}
		if err := json.NewEncoder(w).Encode(data); err != nil {
			log.Print(err)
		}
	}
}
func read(r *http.Request, to any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(to) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("请求体或字段格式有误")
	}
	return nil
}
func Handler(a *app.Service, password string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/stations", route(func(r *http.Request) (any, error) { return a.List(), nil }))
	mux.HandleFunc("GET /api/template", route(func(r *http.Request) (any, error) { return domain.Ningjia(), nil }))
	mux.HandleFunc("GET /api/stations/{id}", route(func(r *http.Request) (any, error) { return a.Get(r.PathValue("id")) }))
	put := route(func(r *http.Request) (any, error) {
		var c domain.Station
		if err := read(r, &c); err != nil {
			return nil, err
		}
		if err := a.Put(r.PathValue("id"), c, time.Now()); err != nil {
			return nil, err
		}
		return a.Get(c.SiteID)
	})
	mux.HandleFunc("POST /api/stations", put)
	mux.HandleFunc("PUT /api/stations/{id}", put)
	mux.HandleFunc("DELETE /api/stations/{id}", route(func(r *http.Request) (any, error) {
		return true, a.Delete(r.PathValue("id"))
	}))
	mux.HandleFunc("POST /api/stations/{id}/control", route(func(r *http.Request) (any, error) {
		var c app.Command
		if err := read(r, &c); err != nil {
			return nil, err
		}
		if err := a.Control(r.PathValue("id"), c, time.Now()); err != nil {
			return nil, err
		}
		return a.Get(r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/stations/{id}/forecast", route(func(r *http.Request) (any, error) {
		return a.Forecast(r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/stations/{id}/preview", route(func(r *http.Request) (any, error) {
		topic, data, err := a.Preview(r.PathValue("id"))
		return struct {
			Topic  string          `json:"topic"`
			Report json.RawMessage `json:"report"`
		}{topic, data}, err
	}))
	mux.HandleFunc("GET /api/", http.NotFound)
	ui, _ := fs.Sub(assets, "dist")
	mux.Handle("GET /", http.FileServerFS(ui))
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		if r.URL.Path == "/healthz" {
			w.Write([]byte("ok"))
			return
		}
		if password != "" {
			username, pw, ok := r.BasicAuth()
			if !ok || username != "admin" || subtle.ConstantTimeCompare([]byte(pw), []byte(password)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="MCGrid", charset="UTF-8"`)
				http.Error(w, "Unauthorized", 401)
				return
			}
		}
		protected.ServeHTTP(w, r)
	})
}
