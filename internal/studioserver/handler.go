package studioserver

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/escapist001/shtrikhpara/internal/studio"
)

type ImportInput struct {
	Data []byte `json:"data"`
	ID   string `json:"id,omitempty"`
}

func NewHandler(store *Store, dist string) http.Handler {
	router := http.NewServeMux()
	router.HandleFunc("GET /api/studio/health", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, struct {
			Status string `json:"status"`
		}{"ok"}, nil)
	})
	router.HandleFunc("GET /api/studio/projects", func(w http.ResponseWriter, r *http.Request) {
		projects, err := store.List(r.Context())
		reply(w, projects, err)
	})
	router.HandleFunc("POST /api/studio/projects/import", func(w http.ResponseWriter, r *http.Request) {
		data, ok := readBody(w, r)
		if !ok {
			return
		}
		var input ImportInput
		if err := studio.DecodeArchiveEnvelope(data, &input); err != nil {
			writeError(w, errors.Join(errInvalid, err))
			return
		}
		snapshot, verification := studio.VerifyBundle(input.Data)
		if !verification.Valid {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "package verification failed", "validation": verification})
			return
		}
		project := snapshot.Project
		if input.ID != "" {
			project.ID = input.ID
		}
		saved, err := store.Save(r.Context(), project, r.Header.Get("Idempotency-Key"))
		reply(w, saved, err)
	})
	router.HandleFunc("GET /api/studio/projects/{id}/releases/{release}/manifest", func(w http.ResponseWriter, r *http.Request) {
		release, err := store.GetRelease(r.Context(), r.PathValue("id"), r.PathValue("release"))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename="+release.ID+"-manifest.json")
		w.Write(release.Manifest)
	})

	router.HandleFunc("GET /api/studio/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		project, err := store.Get(r.Context(), r.PathValue("id"))
		reply(w, project, err)
	})
	router.HandleFunc("PUT /api/studio/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		var project studio.Project
		if !decodeBody(w, r, &project) {
			return
		}
		if project.ID != r.PathValue("id") {
			writeError(w, errInvalid)
			return
		}
		saved, err := store.Save(r.Context(), project, r.Header.Get("Idempotency-Key"))
		reply(w, saved, err)
	})
	router.HandleFunc("GET /api/studio/projects/{id}/history", func(w http.ResponseWriter, r *http.Request) {
		history, err := store.History(r.Context(), r.PathValue("id"))
		reply(w, history, err)
	})
	router.HandleFunc("POST /api/studio/projects/{id}/releases", func(w http.ResponseWriter, r *http.Request) {
		var input ReleaseInput
		if !decodeBody(w, r, &input) {
			return
		}
		if input.IdempotencyKey == "" {
			input.IdempotencyKey = r.Header.Get("Idempotency-Key")
		}
		release, err := store.CreateRelease(r.Context(), r.PathValue("id"), input)
		reply(w, release, err)
	})
	router.HandleFunc("GET /api/studio/projects/{id}/releases/{release}", func(w http.ResponseWriter, r *http.Request) {
		release, err := store.GetRelease(r.Context(), r.PathValue("id"), r.PathValue("release"))
		reply(w, release, err)
	})
	router.HandleFunc("GET /api/studio/projects/{id}/releases/{release}/bundle", func(w http.ResponseWriter, r *http.Request) {
		bundle, err := store.GetBundle(r.Context(), r.PathValue("id"), r.PathValue("release"))
		if err != nil {
			writeError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename="+r.PathValue("release")+".zip")
		w.Write(bundle)
	})
	router.HandleFunc("POST /api/studio/projects/{id}/releases/{release}/restore", func(w http.ResponseWriter, r *http.Request) {
		var input RestoreInput
		if !decodeBody(w, r, &input) {
			return
		}
		project, err := store.Restore(r.Context(), r.PathValue("id"), r.PathValue("release"), input)
		reply(w, project, err)
	})
	for _, operation := range []string{"compare", "csv", "verify", "release", "bundle", "verify-bundle", "inspect-bundle"} {
		router.HandleFunc("POST /api/studio/"+operation, func(w http.ResponseWriter, r *http.Request) {
			data, ok := readBody(w, r)
			if !ok {
				return
			}
			result, err := studio.Execute(operation, data)
			if err != nil {
				writeError(w, errors.Join(errInvalid, err))
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Write(result)
		})
	}
	if dist != "" {
		router.HandleFunc("GET /", serveStudio(dist))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		router.ServeHTTP(w, r)
	})
}

func serveStudio(dist string) http.HandlerFunc {
	assets := os.DirFS(dist)
	server := http.FileServer(http.FS(assets))
	return func(w http.ResponseWriter, r *http.Request) {
		file := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if file == "" {
			http.ServeFile(w, r, filepath.Join(dist, "index.html"))
			return
		}
		if info, err := fs.Stat(assets, file); err == nil && !info.IsDir() {
			server.ServeHTTP(w, r)
			return
		}
		if path.Ext(file) != "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(dist, "index.html"))
	}
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	limit := int64(studio.MaxInputBytes)
	switch r.URL.Path {
	case "/api/studio/verify-bundle", "/api/studio/inspect-bundle", "/api/studio/projects/import":
		limit = limit*4/3 + 1024
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request exceeds size limit"})
		} else {
			writeError(w, errors.Join(errInvalid, err))
		}
		return nil, false
	}
	return data, true
}

func decodeBody(w http.ResponseWriter, r *http.Request, body any) bool {
	data, ok := readBody(w, r)
	if !ok {
		return false
	}
	if err := studio.Decode(data, body); err != nil {
		writeError(w, errors.Join(errInvalid, err))
		return false
	}
	return true
}

func reply(w http.ResponseWriter, data any, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := err.Error()
	body := map[string]any{}
	var versionConflict *conflict
	switch {
	case errors.As(err, &versionConflict):
		status = http.StatusConflict
		body["version"] = versionConflict.Version
	case errors.Is(err, errNotFound):
		status = http.StatusNotFound
	case errors.Is(err, errInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, errBlocked):
		status = http.StatusUnprocessableEntity
	default:
		log.Printf("studio request failed (%T)", err)
		message = "internal storage error"
	}
	body["error"] = message
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("studio response could not be written (%T)", err)
	}
}
