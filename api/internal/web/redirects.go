package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/jeysel/weather-analytics/api/internal/slug"
)

const redirectCacheControl = "max-age=3600"

func write308(w http.ResponseWriter, req *http.Request, target string) {
	w.Header().Set("Cache-Control", redirectCacheControl)
	http.Redirect(w, req, target, http.StatusPermanentRedirect)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseCidadesQuery(q url.Values) []string {
	var out []string
	for _, key := range []string{"cidades", "city", "cidade"} {
		for _, raw := range q[key] {
			for _, part := range strings.Split(raw, ",") {
				if p := strings.TrimSpace(part); p != "" {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

func (r *Renderer) resolveCitySlug(raw string) (CitySlug, bool) {
	s := slug.FromName(raw)
	if s == "" {
		return CitySlug{}, false
	}
	c, ok := r.citiesBySlug[s]
	return c, ok
}

// registerRedirects registra todos os redirecionamentos 308 (antigos e legados)
// direto para o destino final (sem cadeia) com Cache-Control: max-age=3600 (spec 044).
func (r *Renderer) registerRedirects(router chi.Router) {
	redirectMapa := func(indicador string) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			q := req.URL.Query()
			out := url.Values{}
			out.Set("indicador", indicador)
			if d := firstNonEmpty(q.Get("days"), q.Get("dias")); d != "" {
				out.Set("days", d)
			}
			if m := firstNonEmpty(q.Get("meso")); m != "" {
				out.Set("meso", m)
			}
			write308(w, req, "/mapa?"+out.Encode())
		}
	}

	// /temperatura, /Temperatura, /relatorio-extremos -> /mapa?indicador=calor
	router.Get("/temperatura", redirectMapa("calor"))
	router.Get("/Temperatura", redirectMapa("calor"))
	router.Get("/relatorio-extremos", redirectMapa("calor"))

	// /precipitacao, /Precipitacao, /relatorio-chuva-acumulada -> /mapa?indicador=chuva
	router.Get("/precipitacao", redirectMapa("chuva"))
	router.Get("/Precipitacao", redirectMapa("chuva"))
	router.Get("/relatorio-chuva-acumulada", redirectMapa("chuva"))

	// /relatorio-macrorregiao -> /mapa#macrorregioes
	router.Get("/relatorio-macrorregiao", func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		out := url.Values{}
		if d := firstNonEmpty(q.Get("dias"), q.Get("days")); d != "" {
			out.Set("days", d)
		}
		target := "/mapa"
		if enc := out.Encode(); enc != "" {
			target += "?" + enc
		}
		write308(w, req, target+"#macrorregioes")
	})

	// /horario, /Horario, /relatorio-horario -> /cidades/{slug}?aba=hora (Florianópolis padrão; inválido -> /cidades)
	redirectHorario := func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		rawCity := firstNonEmpty(q.Get("city"), q.Get("cidade"))
		targetSlug := "florianopolis"
		if rawCity != "" {
			c, ok := r.resolveCitySlug(rawCity)
			if !ok {
				write308(w, req, "/cidades")
				return
			}
			targetSlug = c.Slug
		} else if _, ok := r.citiesBySlug[targetSlug]; !ok {
			write308(w, req, "/cidades")
			return
		}
		out := url.Values{}
		out.Set("aba", "hora")
		if d := firstNonEmpty(q.Get("days"), q.Get("dias")); d != "" {
			out.Set("days", d)
		}
		write308(w, req, "/cidades/"+targetSlug+"?"+out.Encode())
	}
	router.Get("/horario", redirectHorario)
	router.Get("/Horario", redirectHorario)
	router.Get("/relatorio-horario", redirectHorario)

	// /relatorio-mensal -> /cidades/{slug}?aba=mes (inválido ou ausente -> /cidades)
	router.Get("/relatorio-mensal", func(w http.ResponseWriter, req *http.Request) {
		cidades := parseCidadesQuery(req.URL.Query())
		if len(cidades) == 0 {
			write308(w, req, "/cidades")
			return
		}
		c, ok := r.resolveCitySlug(cidades[0])
		if !ok {
			write308(w, req, "/cidades")
			return
		}
		write308(w, req, "/cidades/"+c.Slug+"?aba=mes")
	})

	// /relatorio-cidade e /Relatorio_por_Cidade:
	//   - 1 município válido -> /cidades/{slug}?aba=dia (+ inicio/fim)
	//   - 2 ou 3 válidos -> /comparativo (+ a/b/c + inicio/fim)
	//   - 4+ válidos -> /comparativo com os 3 primeiros + aviso=limite3
	//   - nenhum ou algum inválido -> /cidades
	redirectRelCidade := func(w http.ResponseWriter, req *http.Request) {
		q := req.URL.Query()
		rawList := parseCidadesQuery(q)
		if len(rawList) == 0 {
			write308(w, req, "/cidades")
			return
		}
		resolved := make([]CitySlug, 0, len(rawList))
		for _, raw := range rawList {
			c, ok := r.resolveCitySlug(raw)
			if !ok {
				write308(w, req, "/cidades")
				return
			}
			resolved = append(resolved, c)
		}

		out := url.Values{}
		if v := firstNonEmpty(q.Get("inicio")); v != "" {
			out.Set("inicio", v)
		}
		if v := firstNonEmpty(q.Get("fim")); v != "" {
			out.Set("fim", v)
		}

		if len(resolved) == 1 {
			out.Set("aba", "dia")
			write308(w, req, "/cidades/"+resolved[0].Slug+"?"+out.Encode())
			return
		}

		out.Set("a", resolved[0].Name)
		out.Set("b", resolved[1].Name)
		if len(resolved) >= 3 {
			out.Set("c", resolved[2].Name)
		}
		if len(resolved) >= 4 {
			out.Set("aviso", "limite3")
		}
		write308(w, req, "/comparativo?"+out.Encode())
	}
	router.Get("/relatorio-cidade", redirectRelCidade)
	router.Get("/Relatorio_por_Cidade", redirectRelCidade)

	// Legados diretos restantes (sem cadeia)
	directLegacy := map[string]string{
		"/Alertas":     "/alertas",
		"/Cidades":     "/cidades",
		"/Comparativo": "/comparativo",
	}
	for oldPath, newPath := range directLegacy {
		dest := newPath
		router.Get(oldPath, func(w http.ResponseWriter, req *http.Request) {
			loc := dest
			if req.URL.RawQuery != "" {
				loc += "?" + req.URL.RawQuery
			}
			write308(w, req, loc)
		})
	}
}
