package handlers

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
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
		"cidades/resumo":  "/api/v1/cidades/resumo?city=Joinville",
		"dias-sem-chuva":  "/api/v1/precipitacao/dias-sem-chuva",
		"extremos/mun":    "/api/v1/extremos/municipios?days=30",
		"extremos/record": "/api/v1/extremos/recordes",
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
