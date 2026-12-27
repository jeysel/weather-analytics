package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
)

func floatP(v float64) *float64 { return &v }

func TestBuildHomeHeadlineRules(t *testing.T) {
	anos := []int{2021, 2022, 2023, 2024, 2025}

	t.Run("semana incompleta tem prioridade", func(t *testing.T) {
		m := BuildHomeHeadline(HomeHeadlineInput{
			SemanaCompleta: false,
			AnosComparados: anos,
			TempMaxAtual:   floatP(35.0),
			TempMaxTipico:  floatP(28.0),
			TempMaxPorAno:  map[int]float64{2021: 28, 2022: 28, 2023: 28, 2024: 28, 2025: 28},
		})
		if m.Tipo != "incompleta" || !strings.Contains(strings.ToLower(m.Titulo), "incomplet") {
			t.Fatalf("esperado manchete de dados incompletos, obtido: %+v", m)
		}
	})

	t.Run("mais quente com diferenca >= 2C", func(t *testing.T) {
		m := BuildHomeHeadline(HomeHeadlineInput{
			SemanaCompleta: true,
			AnosComparados: anos,
			TempMaxAtual:   floatP(32.5),
			TempMaxTipico:  floatP(28.1),
			TempMaxPorAno:  map[int]float64{2021: 29.0, 2022: 28.0, 2023: 27.5, 2024: 28.5, 2025: 27.5},
		})
		if m.Tipo != "calor" || !strings.Contains(m.Titulo, "mais quente desde 2021") {
			t.Fatalf("manchete calor inesperada: %+v", m)
		}
		if strings.Contains(strings.ToLower(m.Titulo+m.Texto), "recorde histórico") {
			t.Fatalf("nunca usar 'recorde histórico': %+v", m)
		}
	})

	t.Run("mais fria com diferenca <= -2C", func(t *testing.T) {
		m := BuildHomeHeadline(HomeHeadlineInput{
			SemanaCompleta: true,
			AnosComparados: anos,
			TempMaxAtual:   floatP(15.0),
			TempMaxTipico:  floatP(19.5),
			TempMaxPorAno:  map[int]float64{2021: 18.0, 2022: 19.0, 2023: 20.0, 2024: 21.0, 2025: 19.5},
		})
		if m.Tipo != "frio" || !strings.Contains(m.Titulo, "mais fria desde 2021") {
			t.Fatalf("manchete frio inesperada: %+v", m)
		}
	})

	t.Run("empate nao dispara calor nem chuva", func(t *testing.T) {
		m := BuildHomeHeadline(HomeHeadlineInput{
			SemanaCompleta: true,
			AnosComparados: anos,
			TempMaxAtual:   floatP(32.0),
			TempMaxTipico:  floatP(28.0),
			TempMaxPorAno:  map[int]float64{2021: 32.0, 2022: 27.0, 2023: 27.0, 2024: 27.0, 2025: 27.0},
			PrecipAtual:    floatP(80.0),
			PrecipTipico:   floatP(30.0),
			PrecipPorAno:   map[int]float64{2021: 80.0, 2022: 20.0, 2023: 20.0, 2024: 15.0, 2025: 15.0},
		})
		if m.Tipo != "neutra" || m.Titulo != "Semana dentro do esperado para a época" {
			t.Fatalf("empate deve gerar manchete neutra, obtido: %+v", m)
		}
	})

	t.Run("mais chuvosa com >= 2x tipica", func(t *testing.T) {
		m := BuildHomeHeadline(HomeHeadlineInput{
			SemanaCompleta: true,
			AnosComparados: anos,
			TempMaxAtual:   floatP(27.0),
			TempMaxTipico:  floatP(27.0),
			TempMaxPorAno:  map[int]float64{2021: 27, 2022: 27, 2023: 27, 2024: 27, 2025: 27},
			PrecipAtual:    floatP(90.0),
			PrecipTipico:   floatP(40.0),
			PrecipPorAno:   map[int]float64{2021: 45, 2022: 35, 2023: 50, 2024: 30, 2025: 40},
		})
		if m.Tipo != "chuva" || !strings.Contains(m.Titulo, "mais chuvosa desde 2021") {
			t.Fatalf("manchete chuva inesperada: %+v", m)
		}
	})

	t.Run("mais seca com <= 0.5x tipica", func(t *testing.T) {
		m := BuildHomeHeadline(HomeHeadlineInput{
			SemanaCompleta: true,
			AnosComparados: anos,
			TempMaxAtual:   floatP(27.0),
			TempMaxTipico:  floatP(27.0),
			TempMaxPorAno:  map[int]float64{2021: 27, 2022: 27, 2023: 27, 2024: 27, 2025: 27},
			PrecipAtual:    floatP(10.0),
			PrecipTipico:   floatP(40.0),
			PrecipPorAno:   map[int]float64{2021: 30, 2022: 35, 2023: 50, 2024: 40, 2025: 45},
		})
		if m.Tipo != "seca" || !strings.Contains(m.Titulo, "mais seca desde 2021") {
			t.Fatalf("manchete seca inesperada: %+v", m)
		}
	})

	t.Run("menos de 3 anos historicos", func(t *testing.T) {
		m := BuildHomeHeadline(HomeHeadlineInput{
			SemanaCompleta: true,
			AnosComparados: []int{2024, 2025},
		})
		if m.Tipo != "neutra" {
			t.Fatalf("esperado neutra sem historico suficiente, obtido: %+v", m)
		}
	})
}

func TestBuildHomeSubtitles_MacroGroupRule(t *testing.T) {
	anos := []int{2021, 2022, 2023, 2024, 2025}

	t.Run("todas do litoral e Vale superam todas do Oeste", func(t *testing.T) {
		macros := []HomeMacrorregiaoItem{
			{Macrorregiao: "Grande Florianópolis", Diferenca: floatP(5.2)},
			{Macrorregiao: "Vale do Itajaí", Diferenca: floatP(4.8)},
			{Macrorregiao: "Foz do Rio Itajaí / Nordeste", Diferenca: floatP(4.5)},
			{Macrorregiao: "Sul Catarinense", Diferenca: floatP(4.1)},
			{Macrorregiao: "Meio Oeste", Diferenca: floatP(3.0)},
			{Macrorregiao: "Grande Oeste", Diferenca: floatP(2.4)},
		}
		_, sub := BuildHomeSubtitles(nil, macros, anos)
		if sub != "O litoral e o Vale esquentaram mais que o Oeste" {
			t.Fatalf("esperado titulo conclusivo, obtido: %q", sub)
		}
	})

	t.Run("Vale do Itajai em ultimo volta para titulo descritivo", func(t *testing.T) {
		macros := []HomeMacrorregiaoItem{
			{Macrorregiao: "Grande Florianópolis", Diferenca: floatP(5.2)},
			{Macrorregiao: "Foz do Rio Itajaí / Nordeste", Diferenca: floatP(4.5)},
			{Macrorregiao: "Sul Catarinense", Diferenca: floatP(4.1)},
			{Macrorregiao: "Meio Oeste", Diferenca: floatP(3.0)},
			{Macrorregiao: "Grande Oeste", Diferenca: floatP(2.4)},
			{Macrorregiao: "Vale do Itajaí", Diferenca: floatP(1.1)},
		}
		_, sub := BuildHomeSubtitles(nil, macros, anos)
		if sub != "Máxima média da semana por macrorregião" {
			t.Fatalf("com Vale do Itajai em ultimo deve usar titulo descritivo, obtido: %q", sub)
		}
	})
}

func TestBuildHomeSubtitles(t *testing.T) {
	anos := []int{2021, 2022, 2023}
	serieSuperou := []HomeSerieItem{
		{Date: "2026-12-23", Atual: floatP(31), HistMax: floatP(30), HistMin: floatP(24)},
		{Date: "2026-12-24", Atual: floatP(32), HistMax: floatP(30), HistMin: floatP(24)},
		{Date: "2026-12-25", Atual: floatP(33), HistMax: floatP(30), HistMin: floatP(24)},
		{Date: "2026-12-26", Atual: floatP(35), HistMax: floatP(30), HistMin: floatP(24)},
	}
	macrosDiff := []HomeMacrorregiaoItem{
		{Macrorregiao: "Grande Florianópolis", Atual: floatP(34.1), Tipica: floatP(27.7), Diferenca: floatP(6.4)},
		{Macrorregiao: "Vale do Itajaí", Atual: floatP(33.5), Tipica: floatP(27.7), Diferenca: floatP(5.8)},
		{Macrorregiao: "Foz do Rio Itajaí / Nordeste", Atual: floatP(33.2), Tipica: floatP(27.5), Diferenca: floatP(5.7)},
		{Macrorregiao: "Sul Catarinense", Atual: floatP(32.5), Tipica: floatP(27.6), Diferenca: floatP(4.9)},
		{Macrorregiao: "Meio Oeste", Atual: floatP(31.5), Tipica: floatP(28.0), Diferenca: floatP(3.5)},
		{Macrorregiao: "Grande Oeste", Atual: floatP(31.7), Tipica: floatP(29.0), Diferenca: floatP(2.7)},
	}
	sTitle, mTitle := BuildHomeSubtitles(serieSuperou, macrosDiff, anos)
	if !strings.Contains(sTitle, "4 dias") {
		t.Fatalf("esperado subtítulo conclusivo de 4 dias, obtido: %q", sTitle)
	}
	if mTitle != "O litoral e o Vale esquentaram mais que o Oeste" {
		t.Fatalf("esperado subtítulo conclusivo de grupo, obtido: %q", mTitle)
	}

	// Sem histórico -> títulos descritivos neutros
	sNeutral, mNeutral := BuildHomeSubtitles(serieSuperou, macrosDiff, nil)
	if sNeutral != "Máxima média diária nos últimos 30 dias" || mNeutral != "Máxima média da semana por macrorregião" {
		t.Fatalf("esperado subtítulos neutros, obtido: %q / %q", sNeutral, mNeutral)
	}
}

func TestHomeResumoIncompleteCurrentWeekAndInsufficientHistory(t *testing.T) {
	// 2 cidades no seed => 14 municipios-dia esperados; 10 registrados = 71% < 90%.
	runner := &fakeBQ{
		maxDates: map[string]*string{tableDaily: strP("2026-12-26")},
		minDates: map[string]*string{tableDaily: strP("2021-01-01")},
		queryFn: func(sql string, params map[string]any, dest any) error {
			switch dest.(type) {
			case *[]cityNameRow:
				return assignSlice(dest, []cityNameRow{{CityName: "Florianópolis"}, {CityName: "Joinville"}})
			case *[]homeWeekBQRow:
				return assignSlice(dest, []homeWeekBQRow{
					{YearOffset: 0, CityName: "Florianópolis", Mesoregion: bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true}, DaysCount: 5, TempMaxAvg: bigquery.NullFloat64{Float64: 34, Valid: true}, TempMinAvg: bigquery.NullFloat64{Float64: 22, Valid: true}, PrecipSum: bigquery.NullFloat64{Float64: 10, Valid: true}},
					{YearOffset: 0, CityName: "Joinville", Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true}, DaysCount: 5, TempMaxAvg: bigquery.NullFloat64{Float64: 35, Valid: true}, TempMinAvg: bigquery.NullFloat64{Float64: 23, Valid: true}, PrecipSum: bigquery.NullFloat64{Float64: 12, Valid: true}},
					// Apenas 2 anos históricos completos (< 3)
					{YearOffset: 1, CityName: "Florianópolis", Mesoregion: bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 28, Valid: true}},
					{YearOffset: 1, CityName: "Joinville", Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 28, Valid: true}},
					{YearOffset: 2, CityName: "Florianópolis", Mesoregion: bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 28, Valid: true}},
					{YearOffset: 2, CityName: "Joinville", Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 28, Valid: true}},
				})
			case *[]homeSerieBQRow:
				return assignSlice(dest, []homeSerieBQRow{})
			default:
				return nil
			}
		},
	}

	h := setupTestAPI(t, runner)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var resp HomeResumoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.SemanaCompleta {
		t.Fatal("esperado semana_completa=false para cobertura <90%")
	}
	if resp.Manchete.Tipo != "incompleta" {
		t.Fatalf("esperado manchete incompleta, obtido: %+v", resp.Manchete)
	}
	if len(resp.AnosComparados) != 0 || resp.Estado.TempMaxMedia.Tipico != nil {
		t.Fatalf("com <3 anos, comparacao deve voltar nula: anos=%v estado=%+v", resp.AnosComparados, resp.Estado)
	}
}

func TestHomeResumoComparableCitiesOnly(t *testing.T) {
	// Cidade "Nova" só existe no ano 0; Cidade "Antiga" existe em 0, 1, 2, 3.
	// A média estadual comparável deve usar apenas "Antiga" (30.0 vs 26.0), não misturar "Nova" (40.0).
	runner := &fakeBQ{
		maxDates: map[string]*string{tableDaily: strP("2026-12-26")},
		minDates: map[string]*string{tableDaily: strP("2023-01-01")},
		queryFn: func(sql string, params map[string]any, dest any) error {
			switch dest.(type) {
			case *[]cityNameRow:
				return assignSlice(dest, []cityNameRow{{CityName: "Antiga"}})
			case *[]homeWeekBQRow:
				return assignSlice(dest, []homeWeekBQRow{
					{YearOffset: 0, CityName: "Antiga", Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 30.0, Valid: true}, TempMinAvg: bigquery.NullFloat64{Float64: 20.0, Valid: true}, PrecipSum: bigquery.NullFloat64{Float64: 20.0, Valid: true}},
					{YearOffset: 0, CityName: "Nova", Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 40.0, Valid: true}, TempMinAvg: bigquery.NullFloat64{Float64: 30.0, Valid: true}, PrecipSum: bigquery.NullFloat64{Float64: 0.0, Valid: true}},
					{YearOffset: 1, CityName: "Antiga", Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 26.0, Valid: true}, TempMinAvg: bigquery.NullFloat64{Float64: 18.0, Valid: true}, PrecipSum: bigquery.NullFloat64{Float64: 25.0, Valid: true}},
					{YearOffset: 2, CityName: "Antiga", Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 26.0, Valid: true}, TempMinAvg: bigquery.NullFloat64{Float64: 18.0, Valid: true}, PrecipSum: bigquery.NullFloat64{Float64: 25.0, Valid: true}},
					{YearOffset: 3, CityName: "Antiga", Mesoregion: bigquery.NullString{StringVal: "Norte", Valid: true}, DaysCount: 7, TempMaxAvg: bigquery.NullFloat64{Float64: 26.0, Valid: true}, TempMinAvg: bigquery.NullFloat64{Float64: 18.0, Valid: true}, PrecipSum: bigquery.NullFloat64{Float64: 25.0, Valid: true}},
				})
			case *[]homeSerieBQRow:
				return assignSlice(dest, []homeSerieBQRow{})
			default:
				return nil
			}
		},
	}

	h := setupTestAPI(t, runner)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil))
	var resp HomeResumoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Estado.TempMaxMedia.Atual == nil || *resp.Estado.TempMaxMedia.Atual != 30.0 {
		t.Fatalf("média estadual deve considerar só cidades comparáveis (30.0), obtido: %+v", resp.Estado.TempMaxMedia)
	}
	if resp.Estado.TempMaxMedia.Tipico == nil || *resp.Estado.TempMaxMedia.Tipico != 26.0 {
		t.Fatalf("típico esperado 26.0, obtido: %+v", resp.Estado.TempMaxMedia)
	}
}

func TestHomeResumoYearBoundaryAndLeapDay(t *testing.T) {
	for _, tc := range []struct {
		name       string
		anchor     string
		wantInicio string
	}{
		{"virada de ano", "2026-01-03", "2025-12-28"},
		{"ano bissexto 29/02", "2024-03-02", "2024-02-25"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var capturedWeekSQL string
			runner := &fakeBQ{
				maxDates: map[string]*string{tableDaily: strP(tc.anchor)},
				minDates: map[string]*string{tableDaily: strP("2021-01-01")},
				queryFn: func(sql string, params map[string]any, dest any) error {
					switch dest.(type) {
					case *[]cityNameRow:
						return assignSlice(dest, []cityNameRow{{CityName: "Florianópolis"}})
					case *[]homeWeekBQRow:
						capturedWeekSQL = sql
						return assignSlice(dest, []homeWeekBQRow{{
							YearOffset: 0, CityName: "Florianópolis", DaysCount: 7,
							TempMaxAvg: bigquery.NullFloat64{Float64: 29.0, Valid: true},
						}})
					case *[]homeSerieBQRow:
						return assignSlice(dest, []homeSerieBQRow{})
					}
					return nil
				},
			}
			h := setupTestAPI(t, runner)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil))
			var resp HomeResumoResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if resp.Periodo == nil || resp.Periodo.Inicio != tc.wantInicio || resp.Periodo.Fim != tc.anchor {
				t.Fatalf("período inesperado: %+v", resp.Periodo)
			}
			if !strings.Contains(capturedWeekSQL, "SELECT DISTINCT") || !strings.Contains(capturedWeekSQL, "INTERVAL year_offset YEAR") {
				t.Fatalf("SQL deve deduplicar datas deslocadas por ano (29/02): %s", capturedWeekSQL)
			}
		})
	}
}

func TestHomeResumoEmptyMart(t *testing.T) {
	emptyBQ := &fakeBQ{maxDates: map[string]*string{}, minDates: map[string]*string{}}
	h := setupTestAPI(t, emptyBQ)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200 em mart vazio, obtido %d", rec.Code)
	}
	var resp HomeResumoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Periodo != nil || resp.Manchete.Tipo != "vazio" {
		t.Fatalf("resposta de mart vazio inesperada: %+v", resp)
	}
}

func TestHomeResumoCacheAndCoalescing(t *testing.T) {
	var weekCalls atomic.Int32
	d := civil.Date{Year: 2026, Month: 12, Day: 26}
	anchor := "2026-12-26"
	var mu sync.Mutex

	runner := &fakeBQ{
		maxDates: map[string]*string{tableDaily: &anchor},
		minDates: map[string]*string{tableDaily: strP("2021-01-01")},
		queryFn: func(sql string, params map[string]any, dest any) error {
			switch dest.(type) {
			case *[]cityNameRow:
				return assignSlice(dest, []cityNameRow{{CityName: "Florianópolis"}})
			case *[]homeWeekBQRow:
				weekCalls.Add(1)
				time.Sleep(20 * time.Millisecond)
				return assignSlice(dest, []homeWeekBQRow{{
					YearOffset: 0, CityName: "Florianópolis", DaysCount: 7,
					TempMaxAvg: bigquery.NullFloat64{Float64: 30.0, Valid: true},
				}})
			case *[]homeSerieBQRow:
				return assignSlice(dest, []homeSerieBQRow{{
					CurrentDate: bigquery.NullDate{Date: d, Valid: true},
					YearOffset:  0,
					TempMaxAvg:  bigquery.NullFloat64{Float64: 30.0, Valid: true},
				}})
			}
			return nil
		},
	}

	h := setupTestAPI(t, runner)
	var wg sync.WaitGroup
	for i := 0; i < 15; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil))
			if rec.Code != http.StatusOK {
				t.Errorf("esperado 200, obtido %d", rec.Code)
			}
		}()
	}
	wg.Wait()
	if weekCalls.Load() != 1 {
		t.Fatalf("esperada 1 query para 15 chamadas simultâneas (coalescing + cache), obtido %d", weekCalls.Load())
	}

	// Muda a data-âncora -> invalida o cache.
	mu.Lock()
	runner.maxDates[tableDaily] = strP("2026-12-27")
	mu.Unlock()
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec2.Code)
	}
	if weekCalls.Load() != 2 {
		t.Fatalf("esperada nova query após troca da data-âncora, obtido %d", weekCalls.Load())
	}
}

func TestHomeResumoResponseShape(t *testing.T) {
	h := setupTestAPI(t, defaultFakeBQ())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var resp HomeResumoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Municipios) != 1 || resp.Municipios[0].Slug != "florianopolis" {
		t.Fatalf("slug esperado 'florianopolis', obtido: %+v", resp.Municipios)
	}
}
