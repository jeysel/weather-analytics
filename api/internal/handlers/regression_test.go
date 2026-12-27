package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
)

func TestNoSchemaOrInternalHostInResponses(t *testing.T) {
	h := setupTestAPI(t, defaultFakeBQ())

	cases := []struct {
		name     string
		path     string
		wantCode int
	}{
		{"200 ref", "/api/v1/ref/daily-meta", http.StatusOK},
		{"200 home", "/api/v1/home/resumo", http.StatusOK},
		{"404 meso", "/api/v1/temperatura/rankings?meso=Inexistente", http.StatusNotFound},
		{"422 comparativo", "/api/v1/comparativo/cidades-serie?cities=Florian%C3%B3polis", http.StatusUnprocessableEntity},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Host = "weather-analytics-production.internal"
			req.Header.Set("X-Forwarded-Host", "weather-analytics-production.internal")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("esperado %d, obtido %d: %s", tc.wantCode, rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if strings.Contains(body, "$schema") {
				t.Errorf("resposta não deve conter $schema: %s", body)
			}
			if strings.Contains(body, ".internal") {
				t.Errorf("resposta não deve conter hostname interno: %s", body)
			}
			for k, vals := range rec.Header() {
				for _, v := range vals {
					if strings.Contains(v, ".internal") || strings.EqualFold(k, "Link") {
						t.Errorf("cabeçalho %s não deve expor Link/.internal: %s", k, v)
					}
				}
			}
		})
	}

	// /openapi.json e /docs continuam respondendo 200
	for _, p := range []string{"/openapi.json", "/docs"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s retornou %d", p, rec.Code)
		}
	}
}

func TestClosedDayAnchorAndUpperBound(t *testing.T) {
	// Alertas tem max_date "2026-09-02" (dia em andamento), mas daily fechado é "2026-09-01".
	base := defaultFakeBQ()
	base.maxDates[tableAlerts] = strP("2026-09-02")
	var capturedSQLs []string
	var capturedMaxDates []any
	origFn := base.queryFn
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		if md, ok := params["max_date"]; ok {
			capturedSQLs = append(capturedSQLs, sql)
			capturedMaxDates = append(capturedMaxDates, md)
		}
		return origFn(sql, params, dest)
	}

	h := setupTestAPI(t, base)
	for _, ep := range []string{
		"/api/v1/alertas/resumo?days=7",
		"/api/v1/alertas/recentes?days=7",
		"/api/v1/temperatura/rankings?days=7",
		"/api/v1/precipitacao/ranking?days=7",
		"/api/v1/relatorio-macrorregiao/dados?dias=30",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ep, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s retornou %d", ep, rec.Code)
		}
	}

	wantAnchor := civil.Date{Year: 2026, Month: 9, Day: 1}
	if len(capturedMaxDates) == 0 {
		t.Fatal("nenhuma consulta com @max_date capturada")
	}
	for i, md := range capturedMaxDates {
		if md != wantAnchor {
			t.Errorf("query %d usou max_date=%v, esperado dia fechado %v", i, md, wantAnchor)
		}
		if !strings.Contains(capturedSQLs[i], "<= @max_date") {
			t.Errorf("query %d sem limite superior <= @max_date: %s", i, capturedSQLs[i])
		}
	}
}

func TestExactNDaysWindowClause(t *testing.T) {
	base := defaultFakeBQ()
	var captured []string
	origFn := base.queryFn
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		if strings.Contains(sql, "DATE_SUB(@max_date") {
			captured = append(captured, sql)
		}
		return origFn(sql, params, dest)
	}

	h := setupTestAPI(t, base)
	for _, ep := range []string{
		"/api/v1/temperatura/rankings?days=7",
		"/api/v1/temperatura/tendencia-mesorregiao?days=7",
		"/api/v1/temperatura/anomalia?days=14",
		"/api/v1/temperatura/mapa?days=7",
		"/api/v1/precipitacao/ranking?days=7",
		"/api/v1/precipitacao/intensidade?days=7",
		"/api/v1/precipitacao/heatmap-mesorregiao?days=7",
		"/api/v1/alertas/resumo?days=7",
		"/api/v1/cidades/clima?city=Florian%C3%B3polis&days=30",
		"/api/v1/comparativo/cidades-serie?cities=Florian%C3%B3polis&cities=Joinville&days=30",
		"/api/v1/relatorio-extremos/dados?dias=30",
		"/api/v1/relatorio-chuva-acumulada/dados?dias=30",
		"/api/v1/relatorio-macrorregiao/dados?dias=30",
		"/api/v1/horario/serie?city=Florian%C3%B3polis&days=7",
		"/api/v1/relatorio-horario/dados?city=Florian%C3%B3polis&days=7",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ep, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s retornou %d", ep, rec.Code)
		}
	}

	for _, sql := range captured {
		if strings.Contains(sql, ">= DATE_SUB(@max_date") {
			t.Errorf("encontrada janela N+1 (>= DATE_SUB(@max_date)): %s", sql)
		}
		if !strings.Contains(sql, "> DATE_SUB(@max_date") || !strings.Contains(sql, "<= @max_date") {
			t.Errorf("janela exata (> DATE_SUB e <= @max_date) ausente: %s", sql)
		}
	}

	// Em dia-vs-historico, a janela dos 30 dias anteriores permanece >= e < @date
	var histSQL string
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		if strings.Contains(sql, "INTERVAL 30 DAY") {
			histSQL = sql
		}
		return origFn(sql, params, dest)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/comparativo/dia-vs-historico?city=Florian%C3%B3polis&date=2026-09-01", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("dia-vs-historico retornou %d", rec.Code)
	}
	if !strings.Contains(histSQL, "date >= DATE_SUB(@date, INTERVAL 30 DAY)") || !strings.Contains(histSQL, "date <  @date") {
		t.Fatalf("janela de dia-vs-historico não deve mudar: %s", histSQL)
	}
}

func TestHourlyAnchorRespectsClosedDay(t *testing.T) {
	base := defaultFakeBQ()
	base.maxDates[tableDaily] = strP("2026-09-01")
	origFn := base.queryFn
	var capturedClosed any
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		if _, ok := dest.(*[]maxDateRow); ok {
			capturedClosed = params["closed_date"]
			// Simula tabela horária devolvendo 2026-09-02 (acima do dia fechado)
			return assignSlice(dest, []maxDateRow{{MaxDate: bigquery.NullDate{Date: civil.Date{Year: 2026, Month: 9, Day: 2}, Valid: true}}})
		}
		return origFn(sql, params, dest)
	}

	h := setupTestAPI(t, base)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/horario/serie?city=Florian%C3%B3polis&days=7", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	if capturedClosed != (civil.Date{Year: 2026, Month: 9, Day: 1}) {
		t.Fatalf("esperado filtro closed_date=2026-09-01 na query horária, obtido %v", capturedClosed)
	}
	var resp HorarioSerieResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.MaxDate == nil || *resp.MaxDate != "2026-09-01" {
		t.Fatalf("esperado max_date limitado a 2026-09-01, obtido %v", resp.MaxDate)
	}
}

func TestLocalTimeNoOffsetShift(t *testing.T) {
	base := defaultFakeBQ()
	obs13h := time.Date(2026, 1, 31, 13, 0, 0, 0, time.UTC)
	var relSQL string
	origFn := base.queryFn
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		switch dest.(type) {
		case *[]horarioSerieBQRow:
			return assignSlice(dest, []horarioSerieBQRow{{
				ObservedAt:   obs13h,
				TemperatureC: bigquery.NullFloat64{Float64: 34.2, Valid: true},
			}})
		case *[]relHorarioAggBQRow:
			relSQL = sql
			return assignSlice(dest, []relHorarioAggBQRow{{
				TempMaxV:  bigquery.NullFloat64{Float64: 34.2, Valid: true},
				TempMaxAt: bigquery.NullString{StringVal: "31/01/2026 13h", Valid: true},
			}})
		}
		return origFn(sql, params, dest)
	}

	h := setupTestAPI(t, base)

	recSerie := httptest.NewRecorder()
	h.ServeHTTP(recSerie, httptest.NewRequest(http.MethodGet, "/api/v1/horario/serie?city=Florian%C3%B3polis&days=7", nil))
	var serieResp HorarioSerieResponse
	if err := json.Unmarshal(recSerie.Body.Bytes(), &serieResp); err != nil {
		t.Fatal(err)
	}
	if len(serieResp.Rows) != 1 || serieResp.Rows[0].ObservedAt != "2026-01-31T13:00:00" {
		t.Fatalf("esperado observed_at sem Z '2026-01-31T13:00:00', obtido: %+v", serieResp.Rows)
	}

	recRel := httptest.NewRecorder()
	h.ServeHTTP(recRel, httptest.NewRequest(http.MethodGet, "/api/v1/relatorio-horario/dados?city=Florian%C3%B3polis&days=7", nil))
	if strings.Contains(relSQL, "America/Sao_Paulo") {
		t.Fatalf("relatorio_horario não deve subtrair America/Sao_Paulo no FORMAT_TIMESTAMP: %s", relSQL)
	}
	var relResp RelatorioHorarioResponse
	if err := json.Unmarshal(recRel.Body.Bytes(), &relResp); err != nil {
		t.Fatal(err)
	}
	if len(relResp.Extremos) == 0 || relResp.Extremos[0].Quando == nil || !strings.Contains(*relResp.Extremos[0].Quando, "13h") {
		t.Fatalf("extremo deve manter 13h: %+v", relResp.Extremos)
	}
}

func TestReportsClampFimToClosedDay(t *testing.T) {
	base := defaultFakeBQ()
	base.maxDates[tableDaily] = strP("2026-09-01")
	var capturedFim any
	origFn := base.queryFn
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		if f, ok := params["fim"]; ok && strings.Contains(sql, "GROUPING SETS") {
			capturedFim = f
		}
		return origFn(sql, params, dest)
	}

	h := setupTestAPI(t, base)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/relatorio-cidade/dados?cidades=Florian%C3%B3polis&inicio=2026-08-25&fim=2026-09-10",
		nil,
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	if capturedFim != (civil.Date{Year: 2026, Month: 9, Day: 1}) {
		t.Fatalf("fim não foi limitado ao dia fechado: %v", capturedFim)
	}
	var resp RelatorioCidadeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.PeriodoLimitado || resp.FimEfetivo == nil || *resp.FimEfetivo != "2026-09-01" {
		t.Fatalf("esperado periodo_limitado=true e fim_efetivo=2026-09-01, obtido: %+v", resp)
	}
}

func TestRelatorioMacrorregiaoPrecipMediaPorMunicipio(t *testing.T) {
	h := setupTestAPI(t, defaultFakeBQ())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/relatorio-macrorregiao/dados?dias=30", nil))
	var resp RelatorioMacrorregiaoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Rows) != 1 || resp.Rows[0].PrecipAcumuladaMedia == nil || *resp.Rows[0].PrecipAcumuladaMedia != 50.0 {
		t.Fatalf("esperado precip_acumulada_media=50.0 na linha, obtido: %+v", resp.Rows)
	}
	if resp.TotalGeral == nil || resp.TotalGeral.PrecipAcumuladaMedia == nil || *resp.TotalGeral.PrecipAcumuladaMedia != 50.0 {
		t.Fatalf("esperado precip_acumulada_media=50.0 no total_geral, obtido: %+v", resp.TotalGeral)
	}
}

func TestRainDayThresholdConsistent(t *testing.T) {
	// 0.5 mm NÃO conta como dia de chuva; 1.0 mm CONTA.
	p05 := 0.5
	p10 := 1.0
	resumo := buildCidadeResumo([]CidadeClimaRow{
		{Date: "2026-08-30", PrecipitationMM: &p05},
		{Date: "2026-08-31", PrecipitationMM: &p10},
	})
	if resumo.DiasChuva != 1 {
		t.Fatalf("esperado 1 dia de chuva (>= 1mm), obtido %d", resumo.DiasChuva)
	}
}

func TestRelatorioMensalCobertura(t *testing.T) {
	closed := civil.Date{Year: 2026, Month: 9, Day: 15}
	if got := daysInMonthForPeriod("2026-09", &closed); got != 15 {
		t.Fatalf("mês corrente deve contar até o dia fechado (15), obtido %d", got)
	}
	if got := daysInMonthForPeriod("2026-08", &closed); got != 31 {
		t.Fatalf("agosto deve ter 31 dias, obtido %d", got)
	}
	if got := daysInMonthForPeriod("2024-02", &closed); got != 29 {
		t.Fatalf("fevereiro bissexto deve ter 29 dias, obtido %d", got)
	}

	h := setupTestAPI(t, defaultFakeBQ())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/relatorio-mensal/dados?cidades=Florian%C3%B3polis&inicio=2026-09&fim=2026-09", nil))
	var resp RelatorioMensalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Meses) != 1 || resp.Meses[0].DiasComDado != 1 || resp.Meses[0].DiasNoPeriodo != 1 {
		t.Fatalf("cobertura mensal inesperada: %+v", resp.Meses)
	}
}

func TestPipelineHealthCoverage(t *testing.T) {
	// defaultFakeBQ: 3 cidades, first_date=2026-08-23, anchor=2026-09-01 (10 dias),
	// distinct_days=9 -> missing_days=1, expected_daily_rows=30, total_daily_rows=27 -> 90.0%.
	h := setupTestAPI(t, defaultFakeBQ())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ref/pipeline-health", nil))
	var resp PipelineHealthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ExpectedDailyRows != 30 || resp.CoveragePct != 90.0 || resp.MissingDays != 1 {
		t.Fatalf("cobertura pipeline-health inesperada: %+v", resp)
	}
}

func TestAlertasRecentesPaginationAndSeverityOrder(t *testing.T) {
	base := defaultFakeBQ()
	var capturedSQL string
	var capturedParams map[string]any
	origFn := base.queryFn
	base.queryFn = func(sql string, params map[string]any, dest any) error {
		if _, ok := dest.(*[]alertaRecenteBQRow); ok {
			capturedSQL = sql
			capturedParams = params
		}
		return origFn(sql, params, dest)
	}

	h := setupTestAPI(t, base)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/alertas/recentes?days=7&limit=15&offset=30", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var resp AlertasRecentesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Total != 42 {
		t.Fatalf("esperado total=42, obtido %d", resp.Total)
	}
	if capturedParams["limit"] != int64(15) || capturedParams["offset"] != int64(30) {
		t.Fatalf("limit/offset inesperados: %+v", capturedParams)
	}
	if !strings.Contains(capturedSQL, "WHEN 'critical' THEN 1") || !strings.Contains(capturedSQL, "WHEN 'low'      THEN 4") {
		t.Fatalf("ordenação por gravidade real ausente: %s", capturedSQL)
	}
}

func TestSazonalReturnsPeriodMetadata(t *testing.T) {
	h := setupTestAPI(t, defaultFakeBQ())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/temperatura/sazonal", nil))
	var resp SazonalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Rows) != 1 || resp.Rows[0].FirstDate == nil || *resp.Rows[0].FirstDate != "2024-01-01" || resp.Rows[0].DaysCount == nil || *resp.Rows[0].DaysCount != 270 {
		t.Fatalf("metadados de período sazonais inesperados: %+v", resp.Rows)
	}
}
