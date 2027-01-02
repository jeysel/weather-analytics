package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"
)

func testStaticFS() fstest.MapFS {
	return fstest.MapFS{
		".vite/manifest.json": &fstest.MapFile{
			Data: []byte(`{"src/main.ts":{"file":"assets/main-abc123.js","css":["assets/main-abc123.css"]}}`),
		},
		"assets/main-abc123.js": &fstest.MapFile{
			Data: []byte(`console.log("ok");`),
		},
		"assets/main-abc123.css": &fstest.MapFile{
			Data: []byte(`body{}`),
		},
		"sc-municipios.geojson": &fstest.MapFile{
			Data: []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"name":"Florianópolis"}},{"type":"Feature","properties":{"name":"Joinville"}},{"type":"Feature","properties":{"name":"Blumenau"}},{"type":"Feature","properties":{"name":"Chapecó"}},{"type":"Feature","properties":{"name":"Herval d'Oeste"}}]}`),
		},
		"favicon.svg": &fstest.MapFile{
			Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"></svg>`),
		},
		"og-image.png": &fstest.MapFile{
			Data: []byte("\x89PNG\r\n\x1a\nfake-og-image"),
		},
	}
}

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()
	r := chi.NewRouter()
	renderer, err := NewRenderer(testStaticFS())
	if err != nil {
		t.Fatalf("NewRenderer falhou: %v", err)
	}
	renderer.RegisterRoutes(r)
	return r
}

func TestHealthReturnsOK(t *testing.T) {
	h := newTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("esperado status=ok, obtido %#v", body)
	}
}

func TestManifestFailFastWhenMissing(t *testing.T) {
	if _, err := NewRenderer(fstest.MapFS{}); err == nil {
		t.Fatal("esperado erro fail-fast quando .vite/manifest.json está ausente")
	}
}

func TestAllPageRoutesRender(t *testing.T) {
	h := newTestRouter(t)
	for _, p := range Pages {
		t.Run(p.PageID, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, p.Path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("rota %s retornou %d", p.Path, rec.Code)
			}
			ct := rec.Header().Get("Content-Type")
			if !strings.Contains(ct, "text/html") {
				t.Fatalf("esperado text/html, obtido %s", ct)
			}
			body := rec.Body.String()
			if !strings.Contains(body, `class="site-nav"`) {
				t.Fatalf("rota %s sem navbar", p.Path)
			}
			if !strings.Contains(body, `data-page="`+p.PageID+`"`) {
				t.Fatalf("rota %s sem data-page=%s", p.Path, p.PageID)
			}
			if !strings.Contains(body, `/static/api/assets/main-abc123.js`) {
				t.Fatalf("rota %s sem script main_js do manifest", p.Path)
			}
		})
	}
}

func TestMenuHasSixItemsWithoutSubmenu(t *testing.T) {
	menu := BuildMenu(Pages)
	if len(menu) != 6 {
		t.Fatalf("esperados exatamente 6 itens no menu, obtido %d", len(menu))
	}
	wantLabels := []string{"Início", "Mapa", "Municípios", "Comparar", "Alertas", "Como foi feito"}
	for i, item := range menu {
		if item.IsGroup || len(item.Children) > 0 {
			t.Fatalf("menu não deve ter submenu: %+v", item)
		}
		if item.Page.MenuLabel != wantLabels[i] {
			t.Fatalf("item %d: esperado %q, obtido %q", i, wantLabels[i], item.Page.MenuLabel)
		}
	}
}

func TestSimplifiedRedirects308NoChain(t *testing.T) {
	h := newTestRouter(t)

	cases := []struct {
		from string
		want string
	}{
		{"/temperatura", "/mapa?indicador=calor"},
		{"/Temperatura?days=7&meso=Norte", "/mapa?days=7&indicador=calor&meso=Norte"},
		{"/relatorio-extremos", "/mapa?indicador=calor"},
		{"/precipitacao", "/mapa?indicador=chuva"},
		{"/Precipitacao?dias=30", "/mapa?days=30&indicador=chuva"},
		{"/relatorio-chuva-acumulada", "/mapa?indicador=chuva"},
		{"/relatorio-macrorregiao", "/mapa#macrorregioes"},
		{"/relatorio-macrorregiao?dias=90", "/mapa?days=90#macrorregioes"},
		{"/horario", "/cidades/florianopolis?aba=hora"},
		{"/Horario?city=Joinville&days=7", "/cidades/joinville?aba=hora&days=7"},
		{"/relatorio-horario?city=Inexistente", "/cidades"},
		{"/relatorio-mensal?cidades=Florianopolis", "/cidades/florianopolis?aba=mes"},
		{"/relatorio-mensal?cidades=Inexistente", "/cidades"},
		{"/relatorio-mensal", "/cidades"},
		{"/relatorio-cidade?cidades=Florianopolis&inicio=2026-12-01&fim=2026-12-26", "/cidades/florianopolis?aba=dia&fim=2026-12-26&inicio=2026-12-01"},
		{"/Relatorio_por_Cidade?cidades=Florianopolis,Joinville", "/comparativo?a=Florian%C3%B3polis&b=Joinville"},
		{"/relatorio-cidade?cidades=Florianopolis,Joinville,Blumenau,Chapeco", "/comparativo?a=Florian%C3%B3polis&aviso=limite3&b=Joinville&c=Blumenau"},
		{"/relatorio-cidade?cidades=Inexistente", "/cidades"},
		{"/Alertas?days=7", "/alertas?days=7"},
		{"/Cidades", "/cidades"},
		{"/Comparativo", "/comparativo"},
	}

	for _, tc := range cases {
		t.Run(tc.from, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.from, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusPermanentRedirect {
				t.Fatalf("%s: esperado 308, obtido %d", tc.from, rec.Code)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "max-age=3600" {
				t.Fatalf("%s: esperado Cache-Control max-age=3600, obtido %q", tc.from, cc)
			}
			got := rec.Header().Get("Location")
			if got != tc.want {
				t.Fatalf("%s: esperado Location=%q, obtido %q", tc.from, tc.want, got)
			}
			// Garante ausência de cadeia: o destino final responde 200 diretamente.
			destPath := strings.SplitN(got, "#", 2)[0]
			req2 := httptest.NewRequest(http.MethodGet, destPath, nil)
			rec2 := httptest.NewRecorder()
			h.ServeHTTP(rec2, req2)
			if rec2.Code != http.StatusOK {
				t.Fatalf("destino %s de %s retornou %d (possível cadeia de redirect)", destPath, tc.from, rec2.Code)
			}
		})
	}
}

func TestNoInternalLinksToRedirectRoutes(t *testing.T) {
	h := newTestRouter(t)
	forbidden := []string{
		`href="/temperatura`,
		`href="/precipitacao`,
		`href="/horario`,
		`href="/relatorio-cidade`,
		`href="/relatorio-mensal`,
		`href="/relatorio-macrorregiao`,
	}
	routes := []string{"/", "/mapa", "/cidades", "/cidades/florianopolis", "/comparativo", "/alertas", "/como-foi-feito", "/metodologia"}
	for _, rt := range routes {
		req := httptest.NewRequest(http.MethodGet, rt, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s retornou %d", rt, rec.Code)
		}
		body := rec.Body.String()
		for _, f := range forbidden {
			if strings.Contains(body, f) {
				t.Errorf("página %s contém link interno para rota que redireciona: %s", rt, f)
			}
		}
	}
}

func TestStaticAssetsCacheControlImmutable(t *testing.T) {
	h := newTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/static/api/assets/main-abc123.js", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	cc := rec.Header().Get("Cache-Control")
	if !strings.Contains(cc, "immutable") {
		t.Fatalf("esperado Cache-Control immutable em asset com hash, obtido %q", cc)
	}
}

func TestStaticFilesCacheControlAndETagRevalidation(t *testing.T) {
	h := newTestRouter(t)

	paths := []string{
		"/static/api/sc-municipios.geojson",
		"/static/api/favicon.svg",
		"/static/api/og-image.png",
	}

	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("esperado 200, obtido %d", rec.Code)
			}
			cc := rec.Header().Get("Cache-Control")
			if cc != "public, max-age=86400" {
				t.Fatalf("esperado Cache-Control 'public, max-age=86400', obtido %q", cc)
			}
			if strings.Contains(cc, "immutable") {
				t.Fatalf("arquivo sem hash %s não deve usar immutable: %q", p, cc)
			}
			etag := rec.Header().Get("ETag")
			if etag == "" {
				t.Fatalf("esperado header ETag em %s", p)
			}

			// Revalidação condicional com If-None-Match (exato, fraco W/, lista e *) deve retornar 304 sem corpo.
			matchHeaders := []struct {
				name  string
				value string
			}{
				{"exato", etag},
				{"fraco", "W/" + etag},
				{"lista", `"outro", W/` + etag + `, "terceiro"`},
				{"asterisco", "*"},
			}
			for _, tc := range matchHeaders {
				t.Run("304_"+tc.name, func(t *testing.T) {
					req304 := httptest.NewRequest(http.MethodGet, p, nil)
					req304.Header.Set("If-None-Match", tc.value)
					rec304 := httptest.NewRecorder()
					h.ServeHTTP(rec304, req304)
					if rec304.Code != http.StatusNotModified {
						t.Fatalf("%s (%q): esperado 304 Not Modified, obtido %d", tc.name, tc.value, rec304.Code)
					}
					if rec304.Body.Len() != 0 {
						t.Fatalf("%s: esperado corpo vazio em 304, obtido %d bytes", tc.name, rec304.Body.Len())
					}
					if rec304.Header().Get("ETag") != etag {
						t.Fatalf("%s: esperado ETag %q em 304, obtido %q", tc.name, etag, rec304.Header().Get("ETag"))
					}
				})
			}

			// ETag diferente deve responder 200 com o arquivo completo.
			reqMiss := httptest.NewRequest(http.MethodGet, p, nil)
			reqMiss.Header.Set("If-None-Match", `"outro-etag"`)
			recMiss := httptest.NewRecorder()
			h.ServeHTTP(recMiss, reqMiss)
			if recMiss.Code != http.StatusOK || recMiss.Body.Len() == 0 {
				t.Fatalf("esperado 200 com corpo para ETag diferente, obtido %d (%d bytes)", recMiss.Code, recMiss.Body.Len())
			}
		})
	}
}

func TestReadyEndpointSuccessAndSanitizedError(t *testing.T) {
	rOK := chi.NewRouter()
	RegisterReadyRoute(rOK, func(ctx context.Context) error { return nil })
	recOK := httptest.NewRecorder()
	rOK.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if recOK.Code != http.StatusOK || !strings.Contains(recOK.Body.String(), `"ok"`) {
		t.Fatalf("esperado 200 ok, obtido %d %s", recOK.Code, recOK.Body.String())
	}

	rFail := chi.NewRouter()
	RegisterReadyRoute(rFail, func(ctx context.Context) error {
		return errors.New("project=my-secret-proj key=/app/secrets/sa.json")
	})
	recFail := httptest.NewRecorder()
	rFail.ServeHTTP(recFail, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if recFail.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperado 503, obtido %d", recFail.Code)
	}
	body := recFail.Body.String()
	if strings.Contains(body, "my-secret-proj") || strings.Contains(body, "/app/secrets") {
		t.Fatalf("resposta 503 vazou detalhes internos: %s", body)
	}
}

func TestFontPreloadResolvedFromManifest(t *testing.T) {
	fsWithFont := fstest.MapFS{
		".vite/manifest.json": &fstest.MapFile{
			Data: []byte(`{
				"src/main.ts": {
					"file": "assets/main-abc123.js",
					"css": ["assets/main-abc123.css"],
					"assets": [
						"assets/archivo-latin-ext-wdth-normal-999.woff2",
						"assets/archivo-vietnamese-wdth-normal-888.woff2",
						"assets/archivo-latin-wdth-normal-777.woff2"
					]
				}
			}`),
		},
		"assets/main-abc123.js":                      &fstest.MapFile{Data: []byte(`console.log(1);`)},
		"assets/main-abc123.css":                     &fstest.MapFile{Data: []byte(`body{}`)},
		"assets/archivo-latin-wdth-normal-777.woff2": &fstest.MapFile{Data: []byte(`woff2`)},
		"sc-municipios.geojson":                      &fstest.MapFile{Data: []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"name":"Florianópolis"}}]}`)},
	}

	assets, err := LoadMainEntry(fsWithFont)
	if err != nil {
		t.Fatalf("LoadMainEntry falhou: %v", err)
	}
	want := "/static/api/assets/archivo-latin-wdth-normal-777.woff2"
	if assets.FontPreload != want {
		t.Fatalf("esperado FontPreload=%q, obtido %q", want, assets.FontPreload)
	}

	r := chi.NewRouter()
	renderer, err := NewRenderer(fsWithFont)
	if err != nil {
		t.Fatal(err)
	}
	renderer.RegisterRoutes(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `rel="preload" href="`+want+`" as="font" type="font/woff2" crossorigin`) {
		t.Fatalf("tag de preload da fonte latina ausente no HTML: %s", body)
	}
	if strings.Contains(body, "latin-ext") {
		t.Fatalf("não deve pré-carregar subset latin-ext no HTML")
	}
}

func TestCidadeSlugRouteAnd404(t *testing.T) {
	h := newTestRouter(t)

	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/cidades/herval-d-oeste", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("esperado 200 para /cidades/herval-d-oeste, obtido %d", recOK.Code)
	}
	body := recOK.Body.String()
	if !strings.Contains(body, "Herval d&#39;Oeste") && !strings.Contains(body, "Herval d'Oeste") {
		t.Fatalf("título da página não contém nome do município")
	}
	if !strings.Contains(body, `https://weather.jeysel.dev/cidades/herval-d-oeste`) {
		t.Fatalf("canonical do município ausente")
	}

	rec404 := httptest.NewRecorder()
	h.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/cidades/cidade-inexistente", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("esperado 404 para slug desconhecido, obtido %d", rec404.Code)
	}
}

func TestCustom404Page(t *testing.T) {
	h := newTestRouter(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/rota-que-nao-existe", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperado status 404 real, obtido %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Página não encontrada") || !strings.Contains(body, `id="busca-404"`) || !strings.Contains(body, `href="/"`) {
		t.Fatalf("página 404 deve conter busca de município e link para Home")
	}
}

func TestSEOEndpointsAndMetaTags(t *testing.T) {
	h := newTestRouter(t)

	recHome := httptest.NewRecorder()
	h.ServeHTTP(recHome, httptest.NewRequest(http.MethodGet, "/", nil))
	homeHTML := recHome.Body.String()
	for _, want := range []string{
		`lang="pt-BR"`,
		`rel="canonical" href="https://weather.jeysel.dev/"`,
		`property="og:image" content="https://weather.jeysel.dev/static/api/og-image.png"`,
		`href="/static/api/favicon.svg"`,
		`CC BY 4.0`,
		`licença MIT`,
	} {
		if !strings.Contains(homeHTML, want) {
			t.Errorf("Home HTML sem %q", want)
		}
	}

	recMap := httptest.NewRecorder()
	h.ServeHTTP(recMap, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	if recMap.Code != http.StatusOK || !strings.Contains(recMap.Body.String(), "https://weather.jeysel.dev/cidades/florianopolis") {
		t.Fatalf("sitemap.xml inválido: %d %s", recMap.Code, recMap.Body.String())
	}

	recRob := httptest.NewRecorder()
	h.ServeHTTP(recRob, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
	if recRob.Code != http.StatusOK {
		t.Fatalf("robots.txt: esperado status 200, obtido %d", recRob.Code)
	}
	if ct := recRob.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("robots.txt: esperado Content-Type text/plain, obtido %q", ct)
	}
	wantRobots := "User-agent: *\nAllow: /\nSitemap: https://weather.jeysel.dev/sitemap.xml\n"
	if got := recRob.Body.String(); got != wantRobots {
		t.Errorf("robots.txt: esperado %q, obtido %q", wantRobots, got)
	}
}

func TestHomeSSRStabilityPlaceholders(t *testing.T) {
	h := newTestRouter(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200 na Home, obtido %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="home-main" aria-busy="true"`,
		`<div class="city-spotlight" id="home-spotlight">`,
		`<a id="spot-nome" href="/cidades">Município em destaque</a>`,
		`id="home-kpis"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Home SSR sem %q", want)
		}
	}
	if strings.Contains(body, `id="home-spotlight" hidden`) {
		t.Errorf("#home-spotlight não deve iniciar com hidden no SSR")
	}
	if got := strings.Count(body, `class="kpi-item"`); got != 3 {
		t.Errorf("esperados 3 .kpi-item iniciais em #home-kpis, obtido %d", got)
	}
}

func TestOtherPagesSSRStabilityPlaceholders(t *testing.T) {
	h := newTestRouter(t)

	cases := []struct {
		path  string
		wants []string
	}{
		{
			path: "/cidades/florianopolis",
			wants: []string{
				`id="cidade-detalhe-main" aria-busy="true"`,
				`id="cidade-semana-kpis"`,
				`Média das máximas da semana`,
				`id="cidade-dia-periodo" class="period-group"`,
				`id="cidade-hora-periodo" class="period-group"`,
			},
		},
		{
			path: "/comparativo",
			wants: []string{
				`id="cmp-main" aria-busy="true"`,
				`id="cmp-cidades-periodo" class="period-group"`,
			},
		},
		{
			path: "/alertas",
			wants: []string{
				`id="alertas-main" aria-busy="true"`,
				`id="alertas-periodo" class="period-group"`,
				`class="table-wrap alertas-table-wrap"`,
			},
		},
		{
			path: "/mapa",
			wants: []string{
				`id="mapa-main" aria-busy="true"`,
				`id="mapa-periodo" class="period-group"`,
				`chart-legend--map`,
			},
		},
		{
			path: "/cidades",
			wants: []string{
				`id="cidades-main" aria-busy="true"`,
				`chart-legend--map`,
			},
		},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s retornou %d", tc.path, rec.Code)
		}
		body := rec.Body.String()
		for _, w := range tc.wants {
			if !strings.Contains(body, w) {
				t.Errorf("%s SSR sem %q", tc.path, w)
			}
		}
	}
}

func TestSensitivePathsReturn404(t *testing.T) {
	h := newTestRouter(t)

	for _, p := range []string{"/.env", "/.env.local", "/.git/config"} {
		t.Run(p, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s: esperado 404 Not Found, obtido %d", p, rec.Code)
			}
		})
	}
}
