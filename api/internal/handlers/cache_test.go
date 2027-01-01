package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

// homeCacheFake devolve um fake cuja Home reflete `temp` na semana atual, com
// falha e atraso controláveis, e uma versão de coleta alterável.
type homeCacheFake struct {
	mu        sync.Mutex
	anchor    string
	extracted string
	temp      float64
	fail      bool
	delay     time.Duration
	weekCalls atomic.Int32
}

func (h *homeCacheFake) set(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fn()
}

func (h *homeCacheFake) runner() *fakeBQ {
	return &fakeBQ{
		maxDatesFn: func() *string {
			h.mu.Lock()
			defer h.mu.Unlock()
			return strP(h.anchor)
		},
		minDates: map[string]*string{tableDaily: strP("2026-01-01")},
		extractedFn: func() *string {
			h.mu.Lock()
			defer h.mu.Unlock()
			return strP(h.extracted)
		},
		queryFn: func(_ string, _ map[string]any, dest any) error {
			if _, ok := dest.(*[]homeWeekBQRow); !ok {
				return nil
			}
			h.weekCalls.Add(1)
			h.mu.Lock()
			temp, fail, delay := h.temp, h.fail, h.delay
			h.mu.Unlock()
			time.Sleep(delay)
			if fail {
				return errors.New("falha simulada")
			}
			return assignSlice(dest, []homeWeekBQRow{{
				CityName:   "Timbó",
				DaysCount:  7,
				TempMaxAvg: bigquery.NullFloat64{Float64: temp, Valid: true},
			}})
		},
	}
}

func getHome(h http.Handler) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil))
	return rec.Code, rec.Body.String()
}

func TestHomeCacheNeverServesOldWeekOnErrorOrDuringCompute(t *testing.T) {
	f := &homeCacheFake{anchor: "2026-12-26", extracted: "v1", temp: 21.5}
	api := setupTestAPI(t, f.runner())

	if code, body := getHome(api); code != 200 || !strings.Contains(body, "21.5") {
		t.Fatalf("primeira semana inesperada: %d %s", code, body)
	}

	// Dia novo com falha no cálculo: erro, nunca a semana anterior como nova.
	f.set(func() { f.anchor, f.extracted, f.temp, f.fail = "2026-12-27", "v2", 33.5, true })
	for i := 0; i < 2; i++ {
		if code, body := getHome(api); code != 500 || strings.Contains(body, "21.5") {
			t.Fatalf("pedido %d após falha devolveu %d %s", i+1, code, body)
		}
	}

	// Pedidos simultâneos durante o cálculo: um só cálculo e todos com a semana nova.
	f.set(func() { f.fail, f.delay = false, 40*time.Millisecond })
	before := f.weekCalls.Load()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, body := getHome(api)
			if code != 200 || !strings.Contains(body, "33.5") || strings.Contains(body, "21.5") {
				t.Errorf("pedido simultâneo devolveu %d %s", code, body)
			}
		}()
		time.Sleep(time.Millisecond)
	}
	wg.Wait()
	if got := f.weekCalls.Load() - before; got != 1 {
		t.Fatalf("esperado 1 cálculo para 20 pedidos, obtidos %d", got)
	}
}

func TestClosedDayCachesRefreshOnSameDayReload(t *testing.T) {
	paths := map[string]string{
		"home":            "/api/v1/home/resumo",
		"pipeline-health": "/api/v1/ref/pipeline-health",
		"cidades/resumo":  "/api/v1/cidades/resumo?city=Joinville",
		"dias-sem-chuva":  "/api/v1/precipitacao/dias-sem-chuva",
		"extremos/mun":    "/api/v1/extremos/municipios?days=30",
		"extremos/record": "/api/v1/extremos/recordes",
		"rel/macro":       "/api/v1/relatorio-macrorregiao/dados?dias=30",
		"rel/extremos":    "/api/v1/relatorio-extremos/dados?dias=30&meso=Norte",
	}
	for name, path := range paths {
		t.Run(name, func(t *testing.T) {
			extracted := "2026-09-02T12:05:00Z"
			var calls int
			fake := defaultFakeBQ()
			base := fake.queryFn
			fake.extractedFn = func() *string { return &extracted }
			fake.queryFn = func(sql string, params map[string]any, dest any) error {
				if strings.Contains(sql, tableDaily) {
					calls++
				}
				return base(sql, params, dest)
			}
			api := setupTestAPI(t, fake)
			get := func() int {
				t.Helper()
				before := calls
				rec := httptest.NewRecorder()
				api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
				if rec.Code != 200 {
					t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
				}
				return calls - before
			}
			if get() == 0 {
				t.Fatal("primeiro pedido deveria consultar o BigQuery")
			}
			if n := get(); n != 0 {
				t.Fatalf("mesma coleta deveria usar o cache, consultou %d vez(es)", n)
			}
			extracted = "2026-09-02T18:00:00Z"
			if get() == 0 {
				t.Fatal("recarga no mesmo dia deveria descartar o cache")
			}
		})
	}
}

func TestAnchorCacheRespectsLimit(t *testing.T) {
	c := anchorCache[int]{limit: 3}
	for i := 0; i < 10; i++ {
		got, err := c.Do(context.Background(), "v1", fmt.Sprint(i), func() (int, error) { return i, nil })
		if err != nil || got != i {
			t.Fatalf("chave %d devolveu %d, %v", i, got, err)
		}
	}
	if len(c.items) != 3 {
		t.Fatalf("esperadas 3 entradas, obtidas %d", len(c.items))
	}
	if _, ok := c.Get("v1", "9"); !ok {
		t.Fatal("a entrada mais recente deveria estar no cache")
	}
}

func TestRefreshWarmsHomeAndRetriesAfterFailure(t *testing.T) {
	f := &homeCacheFake{anchor: "2026-12-26", extracted: "v1", temp: 21.5}
	runner := f.runner()
	var refreshes atomic.Int32
	runner.refreshFn = func() error {
		if refreshes.Add(1) == 1 {
			return errors.New("BigQuery fora do ar")
		}
		return nil
	}
	r := chi.NewRouter()
	svc := NewService(runner)
	svc.RegisterAll(humachi.New(r, NewHumaConfig()))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.RunRefresher(ctx, time.Hour, time.Millisecond)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for f.weekCalls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if refreshes.Load() != 2 || f.weekCalls.Load() != 1 {
		t.Fatalf("esperadas 2 renovações e 1 cálculo, obtidos %d e %d", refreshes.Load(), f.weekCalls.Load())
	}
	if code, body := getHome(r); code != 200 || !strings.Contains(body, "21.5") {
		t.Fatalf("home aquecida inesperada: %d %s", code, body)
	}
	if got := f.weekCalls.Load(); got != 1 {
		t.Fatalf("o visitante deveria usar o cache aquecido, cálculos: %d", got)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a rotina deveria parar com o contexto")
	}
}

func TestPipelineHealthWarmedByRefresherAndFailureNotCached(t *testing.T) {
	var phCalls atomic.Int32
	var failPH atomic.Bool

	fake := defaultFakeBQ()
	base := fake.queryFn
	fake.queryFn = func(sql string, params map[string]any, dest any) error {
		if _, ok := dest.(*[]pipelineHealthBQRow); ok {
			phCalls.Add(1)
			if failPH.Load() {
				return errors.New("falha simulada em pipeline-health")
			}
		}
		return base(sql, params, dest)
	}

	r := chi.NewRouter()
	svc := NewService(fake)
	svc.RegisterAll(humachi.New(r, NewHumaConfig()))

	// Falha no cálculo não grava no cache e retorna 500.
	failPH.Store(true)
	recFail := httptest.NewRecorder()
	r.ServeHTTP(recFail, httptest.NewRequest(http.MethodGet, "/api/v1/ref/pipeline-health", nil))
	if recFail.Code != http.StatusInternalServerError {
		t.Fatalf("esperado 500 em falha, obtido %d", recFail.Code)
	}

	// Recupera e aquece via refreshOnce: visitante não consulta o BigQuery.
	failPH.Store(false)
	if err := svc.refreshOnce(context.Background()); err != nil {
		t.Fatalf("refreshOnce falhou: %v", err)
	}
	callsAfterWarm := phCalls.Load()
	recOK := httptest.NewRecorder()
	r.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "/api/v1/ref/pipeline-health", nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("esperado 200 após aquecimento, obtido %d: %s", recOK.Code, recOK.Body.String())
	}
	if phCalls.Load() != callsAfterWarm {
		t.Fatalf("esperadas 0 consultas ao BigQuery com cache aquecido, executou %d", phCalls.Load()-callsAfterWarm)
	}
}

func TestCacheControlHeaders(t *testing.T) {
	status := http.StatusOK
	h := CacheControl(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
		}
		_, _ = w.Write([]byte("x"))
	}))
	cases := []struct {
		path   string
		status int
		want   string
	}{
		{"/api/v1/home/resumo", 200, publicAPICacheControl},
		{"/api/v1/home/resumo", 404, "no-store"},
		{"/api/v1/home/resumo", 422, "no-store"},
		{"/api/v1/home/resumo", 500, "no-store"},
		{"/api/v1/ref/pipeline-health", 200, "no-store"},
		{"/health", 200, "no-store"},
		{"/ready", 200, "no-store"},
		{"/ready", 503, "no-store"},
		{"/", 200, ""},
		{"/temperatura", 308, ""},
	}
	for _, tc := range cases {
		status = tc.status
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if got := rec.Header().Get("Cache-Control"); got != tc.want || rec.Code != tc.status {
			t.Errorf("%s (%d): Cache-Control %q, esperado %q", tc.path, rec.Code, got, tc.want)
		}
	}
}
