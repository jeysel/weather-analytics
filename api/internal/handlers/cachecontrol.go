package handlers

import (
	"net/http"
	"strings"
)

const (
	// Navegador por 5 min e borda por 30 min; os dados mudam uma vez por dia (spec 047).
	publicAPICacheControl = "public, max-age=300, s-maxage=1800"
	noStoreCacheControl   = "no-store"
)

// CacheControl define o Cache-Control de /api/v1/*, /health e /ready pelo status da
// resposta: só GET 200 da API pode ser guardado. As demais rotas não são alteradas.
func CacheControl(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		probe := path == "/health" || path == "/ready"
		if !probe && !strings.HasPrefix(path, "/api/v1/") {
			next.ServeHTTP(w, r)
			return
		}
		cacheable := r.Method == http.MethodGet && !probe && path != "/api/v1/ref/pipeline-health"
		next.ServeHTTP(&cacheControlWriter{ResponseWriter: w, cacheable: cacheable}, r)
	})
}

type cacheControlWriter struct {
	http.ResponseWriter
	cacheable   bool
	wroteHeader bool
}

func (w *cacheControlWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.wroteHeader = true
		value := noStoreCacheControl
		if w.cacheable && code == http.StatusOK {
			value = publicAPICacheControl
		}
		w.Header().Set("Cache-Control", value)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *cacheControlWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

// Unwrap permite que http.ResponseController alcance o writer original.
func (w *cacheControlWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
