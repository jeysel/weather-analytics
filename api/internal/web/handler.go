package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/jeysel/weather-analytics/api/internal/config"
)

//go:embed templates/*.html
var embeddedTemplates embed.FS

//go:embed all:static
var embeddedStatic embed.FS

// DefaultStaticFS devolve o fs.FS dos assets estáticos: usa staticDir quando
// informado; caso contrário usa o embed.FS compilado no binário.
func DefaultStaticFS(staticDir string) (fs.FS, error) {
	if staticDir != "" {
		return os.DirFS(staticDir), nil
	}
	sub, err := fs.Sub(embeddedStatic, "static")
	if err != nil {
		return nil, err
	}
	return sub, nil
}

// Renderer encapsula os templates pré-compilados, assets do Vite, slugs dos
// 295 municípios e o menu central.
type Renderer struct {
	templates     map[string]*template.Template
	assets        Assets
	menu          []MenuItem
	staticFS      fs.FS
	publicBaseURL string
	cities        []CitySlug
	citiesBySlug  map[string]CitySlug
	staticETags   map[string]string
}

var cachedStaticFiles = []string{
	"sc-municipios.geojson",
	"favicon.svg",
	"og-image.png",
}

type templateData struct {
	Page        string
	Title       string
	Description string
	Canonical   string
	OGImage     string
	MainJS      string
	MainCSS     []string
	FontPreload string
	Menu        []MenuItem
	Cities      []CitySlug
	City        *CitySlug
}

// NewRenderer usa a URL pública padrão (https://weather.jeysel.dev).
func NewRenderer(staticFS fs.FS) (*Renderer, error) {
	return NewRendererWithBaseURL(staticFS, config.DefaultPublicBaseURL)
}

// NewRendererWithBaseURL carrega o manifest do Vite (fail-fast), o mapa de
// slugs dos municípios a partir do GeoJSON embarcado e compila todos os templates SSR.
func NewRendererWithBaseURL(staticFS fs.FS, publicBaseURL string) (*Renderer, error) {
	assets, err := LoadMainEntry(staticFS)
	if err != nil {
		return nil, err
	}

	cities, bySlug, err := LoadCitySlugs(staticFS)
	if err != nil {
		return nil, err
	}

	staticETags := make(map[string]string, len(cachedStaticFiles))
	for _, name := range cachedStaticFiles {
		if raw, readErr := fs.ReadFile(staticFS, name); readErr == nil {
			sum := sha256.Sum256(raw)
			staticETags["/static/api/"+name] = fmt.Sprintf("%q", hex.EncodeToString(sum[:16]))
		}
	}

	baseURL := strings.TrimRight(publicBaseURL, "/")
	if baseURL == "" {
		baseURL = config.DefaultPublicBaseURL
	}

	funcMap := template.FuncMap{
		"icon": Icon,
	}

	// Templates de páginas de Pages + templates extras (detalhe de município e 404).
	tmplNames := make([]string, 0, len(Pages)+2)
	for _, p := range Pages {
		tmplNames = append(tmplNames, p.Template)
	}
	tmplNames = append(tmplNames, "cidade-detalhe.html", "404.html")

	tmpls := make(map[string]*template.Template, len(tmplNames))
	for _, name := range tmplNames {
		t, err := template.New("layout.html").Funcs(funcMap).ParseFS(
			embeddedTemplates,
			"templates/layout.html",
			"templates/"+name,
		)
		if err != nil {
			return nil, fmt.Errorf("erro compilando template %s: %w", name, err)
		}
		tmpls[name] = t
	}

	return &Renderer{
		templates:     tmpls,
		assets:        assets,
		menu:          BuildMenu(Pages),
		staticFS:      staticFS,
		publicBaseURL: baseURL,
		cities:        cities,
		citiesBySlug:  bySlug,
		staticETags:   staticETags,
	}, nil
}

// RegisterRoutes registra páginas SSR, /cidades/{slug}, 404, SEO, redirects 308,
// arquivos estáticos e /health no chi.Router.
func (r *Renderer) RegisterRoutes(router chi.Router) {
	// Liveness probe (nunca depende do BigQuery).
	router.Get("/health", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	// SEO: /sitemap.xml, /robots.txt e /favicon.ico.
	router.Get("/sitemap.xml", r.handleSitemap)
	router.Get("/robots.txt", r.handleRobots)
	router.Get("/favicon.ico", func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, "/static/api/favicon.svg", http.StatusMovedPermanently)
	})

	// Páginas SSR a partir da estrutura central Pages.
	for _, page := range Pages {
		p := page
		router.Get(p.Path, func(w http.ResponseWriter, req *http.Request) {
			r.render(w, http.StatusOK, p.Template, templateData{
				Page:        p.PageID,
				Title:       p.Title,
				Description: p.Description,
				Canonical:   r.publicBaseURL + p.Path,
				Cities:      r.cities,
			})
		})
	}

	// Página individual por município (/cidades/{slug}) sem dependência do BigQuery.
	router.Get("/cidades/{slug}", func(w http.ResponseWriter, req *http.Request) {
		slugParam := chi.URLParam(req, "slug")
		city, ok := r.citiesBySlug[slugParam]
		if !ok {
			r.render404(w)
			return
		}
		c := city
		r.render(w, http.StatusOK, "cidade-detalhe.html", templateData{
			Page:        "cidade-detalhe",
			Title:       fmt.Sprintf("%s (SC) — Clima e histórico — Weather Analytics", c.Name),
			Description: fmt.Sprintf("Temperatura, chuva, vento, UV e alertas climáticos de %s, Santa Catarina.", c.Name),
			Canonical:   r.publicBaseURL + "/cidades/" + c.Slug,
			Cities:      r.cities,
			City:        &c,
		})
	})

	// Redirecionamentos 308 sem cadeia (spec 044) com Cache-Control: max-age=3600.
	r.registerRedirects(router)

	// Assets estáticos servidos sob /static/api/ com Cache-Control: immutable para assets com hash
	// e max-age=86400 + ETag para arquivos públicos sem hash (GeoJSON, favicon.svg e og-image.png — specs 050 e 052).
	fileServer := http.StripPrefix("/static/api/", http.FileServer(http.FS(r.staticFS)))
	router.Get("/static/api/*", func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/static/api/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if etag, ok := r.staticETags[req.URL.Path]; ok {
			w.Header().Set("Cache-Control", "public, max-age=86400")
			w.Header().Set("ETag", etag)
			if etagMatches(req.Header.Get("If-None-Match"), etag) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		fileServer.ServeHTTP(w, req)
	})

	// Página 404 real para rotas desconhecidas.
	router.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": http.StatusNotFound,
				"title":  "Not Found",
				"detail": "Endpoint não encontrado.",
			})
			return
		}
		r.render404(w)
	})
}

type sitemapURL struct {
	Loc string `xml:"loc"`
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

func (r *Renderer) handleSitemap(w http.ResponseWriter, _ *http.Request) {
	urls := make([]sitemapURL, 0, len(Pages)+len(r.cities))
	for _, p := range Pages {
		urls = append(urls, sitemapURL{Loc: r.publicBaseURL + p.Path})
	}
	for _, c := range r.cities {
		urls = append(urls, sitemapURL{Loc: r.publicBaseURL + "/cidades/" + c.Slug})
	}
	out, err := xml.MarshalIndent(sitemapURLSet{
		Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9",
		URLs:  urls,
	}, "", "  ")
	if err != nil {
		http.Error(w, "erro gerando sitemap", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(out)
}

func (r *Renderer) handleRobots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "User-agent: *\nAllow: /\nSitemap: %s/sitemap.xml\n", r.publicBaseURL)
}

func (r *Renderer) render404(w http.ResponseWriter) {
	r.render(w, http.StatusNotFound, "404.html", templateData{
		Page:        "404",
		Title:       "Página não encontrada — Weather Analytics",
		Description: "A página solicitada não existe no Weather Analytics.",
		Canonical:   r.publicBaseURL + "/",
		Cities:      r.cities,
	})
}

// RegisterReadyRoute registra GET /ready fora do OpenAPI (spec 032).
func RegisterReadyRoute(router chi.Router, check func(ctx context.Context) error) {
	router.Get("/ready", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if check == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable"})
			return
		}
		if err := check(req.Context()); err != nil {
			slog.Warn("BigQuery readiness check falhou", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable"})
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
}

func (r *Renderer) render(w http.ResponseWriter, status int, tmplName string, data templateData) {
	t, ok := r.templates[tmplName]
	if !ok {
		http.Error(w, "template não encontrado", http.StatusInternalServerError)
		return
	}
	data.MainJS = r.assets.MainJS
	data.MainCSS = r.assets.MainCSS
	data.FontPreload = r.assets.FontPreload
	data.Menu = r.menu
	data.OGImage = r.publicBaseURL + "/static/api/og-image.png"

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout.html", data); err != nil {
		slog.Error("erro renderizando template", "template", tmplName, "error", err)
		http.Error(w, "erro renderizando página", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func etagMatches(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	target := strings.TrimPrefix(etag, "W/")
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(part)
		tag = strings.TrimPrefix(tag, "W/")
		if tag == "*" || tag == target {
			return true
		}
	}
	return false
}
