package webui

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	indexFile    = "index.html"
	assetsPrefix = "assets/"
	revalidate   = "no-cache"
	immutable    = "public, max-age=31536000, immutable"
)

type handler struct {
	root *os.Root
}

func NewHandler(dir string) (http.Handler, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, apperr.Wrap(err, "open web directory")
	}
	index, err := openRegular(root, indexFile)
	if err != nil {
		return nil, apperr.Wrap(errors.Join(err, root.Close()), "open web index")
	}
	if err := index.Close(); err != nil {
		return nil, apperr.Wrap(errors.Join(err, root.Close()), "close web index")
	}
	files := http.NewServeMux()
	files.Handle("GET /", &handler{root: root})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", revalidate)
		files.ServeHTTP(w, r)
	}), nil
}

func openRegular(root *os.Root, name string) (*os.File, error) {
	info, err := root.Stat(name)
	if err != nil {
		return nil, apperr.Wrap(err, "look up web file")
	}
	if !info.Mode().IsRegular() {
		return nil, apperr.Wrap(fs.ErrNotExist, "look up web file")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, apperr.Wrap(err, "open web file")
	}
	return file, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	file, err := openRegular(h.root, name)
	switch {
	case err == nil && strings.HasPrefix(name, assetsPrefix):
		w.Header().Set("Cache-Control", immutable)
	case err != nil && (strings.HasPrefix(r.URL.Path, "/"+assetsPrefix) || path.Ext(name) != ""):
		http.NotFound(w, r)
		return
	case err != nil:
		file, err = openRegular(h.root, indexFile)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() {
		if err := file.Close(); err != nil {
			slog.LogAttrs(r.Context(), slog.LevelWarn, "web file not closed", slog.Any("error", err))
		}
	}()

	info, err := file.Stat()
	if err != nil {
		h.fail(w, r, err)
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	slog.LogAttrs(r.Context(), slog.LevelError, "web interface not served", append(apperr.Attrs(err), slog.Any("error", err))...)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
