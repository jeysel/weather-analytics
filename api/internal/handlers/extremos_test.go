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

func TestExtremosTieNullZeroAndStartDate(t *testing.T) {
	anchor := civil.Date{Year: 2026, Month: time.December, Day: 26}

	t.Run("empate escolhe data mais recente, ignora nulos e preserva zero chuva", func(t *testing.T) {
		rows := []cidadeDailyBQRow{
			{Date: bigquery.NullDate{Date: anchor.AddDays(-3), Valid: true}, TempMaxC: bigquery.NullFloat64{Float64: 36.0, Valid: true}, TempMinC: bigquery.NullFloat64{Valid: false}, PrecipitationMM: bigquery.NullFloat64{Float64: 0.0, Valid: true}},
			{Date: bigquery.NullDate{Date: anchor.AddDays(-1), Valid: true}, TempMaxC: bigquery.NullFloat64{Float64: 36.0, Valid: true}, TempMinC: bigquery.NullFloat64{Float64: 18.0, Valid: true}, PrecipitationMM: bigquery.NullFloat64{Float64: 0.0, Valid: true}},
			{Date: bigquery.NullDate{Date: anchor, Valid: true}, TempMaxC: bigquery.NullFloat64{Valid: false}, TempMinC: bigquery.NullFloat64{Float64: 18.0, Valid: true}, PrecipitationMM: bigquery.NullFloat64{Float64: 0.0, Valid: true}},
		}
		res := buildCidadeResumoFromRows("Florianópolis", anchor, rows)
		last := res.Meses[len(res.Meses)-1]
		if last.TempMaxAbs == nil || *last.TempMaxAbs != 36.0 || last.TempMaxAbsData == nil || *last.TempMaxAbsData != "2026-12-25" {
			t.Fatalf("empate de maxima deveria escolher 2026-12-25, obtido %+v", last)
		}
		if last.TempMinAbs == nil || *last.TempMinAbs != 18.0 || last.TempMinAbsData == nil || *last.TempMinAbsData != "2026-12-26" {
			t.Fatalf("empate de minima deveria escolher 2026-12-26, obtido %+v", last)
		}
		if last.PrecipMaxDia == nil || *last.PrecipMaxDia != 0.0 {
			t.Fatalf("periodo sem chuva deve manter precip_max_dia=0, obtido %+v", last)
		}
	})

	t.Run("extremos/municipios usa date <= @max_date (exclui dia em andamento) e ORDER BY valor, date DESC", func(t *testing.T) {
		var capturedSQL string
		runner := &fakeBQ{
			maxDates: map[string]*string{tableDaily: strP("2026-12-26")},
			queryFn: func(sql string, params map[string]any, dest any) error {
				if _, ok := dest.(*[]extremoMunBQRow); ok {
					capturedSQL = sql
					return assignSlice(dest, []extremoMunBQRow{{
						CityName:         "Botuverá",
						TempMax:          bigquery.NullFloat64{Float64: 40.4, Valid: true},
						TempMaxData:      bigquery.NullDate{Date: anchor, Valid: true},
						TempMin:          bigquery.NullFloat64{Float64: 19.1, Valid: true},
						TempMinData:      bigquery.NullDate{Date: anchor.AddDays(-2), Valid: true},
						PrecipMaxDia:     bigquery.NullFloat64{Float64: 0.0, Valid: true},
						PrecipMaxDiaData: bigquery.NullDate{Date: anchor, Valid: true},
					}})
				}
				return nil
			},
		}
		h := setupTestAPI(t, runner)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/extremos/municipios?days=30", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
		}
		if !strings.Contains(capturedSQL, "date <= @max_date") || !strings.Contains(capturedSQL, "ORDER BY temp_max_c DESC, date DESC") {
			t.Fatalf("SQL de extremos/municipios não respeita dia fechado ou desempate: %s", capturedSQL)
		}
	})

	t.Run("extremos/recordes por municipio devolve data_inicial real posterior e cobertura", func(t *testing.T) {
		lateStart := civil.Date{Year: 2024, Month: time.June, Day: 1}
		runner := &fakeBQ{
			maxDates: map[string]*string{tableDaily: strP("2026-12-26")},
			queryFn: func(sql string, params map[string]any, dest any) error {
				switch dest.(type) {
				case *[]cityNameRow:
					return assignSlice(dest, []cityNameRow{{CityName: "Timbó"}})
				case *[]cidadeJanelaBQRow:
					return assignSlice(dest, []cidadeJanelaBQRow{
						{Janela: "30d", FirstDate: bigquery.NullDate{Date: anchor.AddDays(-29), Valid: true}, DiasComDado: 30, TempMax: bigquery.NullFloat64{Float64: 35.1, Valid: true}, TempMaxData: bigquery.NullDate{Date: anchor, Valid: true}},
						{Janela: "12m", FirstDate: bigquery.NullDate{Date: anchor.AddDays(-364), Valid: true}, DiasComDado: 350, TempMax: bigquery.NullFloat64{Float64: 38.4, Valid: true}, TempMaxData: bigquery.NullDate{Date: anchor, Valid: true}},
						{Janela: "all", FirstDate: bigquery.NullDate{Date: lateStart, Valid: true}, DiasComDado: 900, TempMax: bigquery.NullFloat64{Float64: 39.2, Valid: true}, TempMaxData: bigquery.NullDate{Date: anchor, Valid: true}},
					})
				}
				return nil
			},
		}
		h := setupTestAPI(t, runner)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/extremos/recordes?city=Timb%C3%B3", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
		}
		var body ExtremosRecordesResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("JSON inválido: %v", err)
		}
		if body.DataInicial == nil || *body.DataInicial != "2024-06-01" {
			t.Fatalf("esperado data_inicial=2024-06-01 para série posterior, obtido %+v", body.DataInicial)
		}
		if body.TodoHistorico == nil || body.TodoHistorico.CoberturaPct <= 0 {
			t.Fatalf("esperado cobertura > 0 em todo_historico: %+v", body.TodoHistorico)
		}
	})
}

func TestHomeResumoIncludesPeaks(t *testing.T) {
	anchor := civil.Date{Year: 2026, Month: time.December, Day: 26}
	runner := &fakeBQ{
		maxDates: map[string]*string{tableDaily: strP("2026-12-26")},
		minDates: map[string]*string{tableDaily: strP("2021-01-01")},
		queryFn: func(sql string, params map[string]any, dest any) error {
			switch dest.(type) {
			case *[]cityNameRow:
				return assignSlice(dest, []cityNameRow{{CityName: "Botuverá"}, {CityName: "São Joaquim"}})
			case *[]homeWeekBQRow:
				return assignSlice(dest, []homeWeekBQRow{
					{
						YearOffset:       0,
						CityName:         "Botuverá",
						Mesoregion:       bigquery.NullString{StringVal: "Vale do Itajaí", Valid: true},
						DaysCount:        7,
						TempMaxAvg:       bigquery.NullFloat64{Float64: 35.0, Valid: true},
						TempMinAvg:       bigquery.NullFloat64{Float64: 22.0, Valid: true},
						PrecipSum:        bigquery.NullFloat64{Float64: 42.0, Valid: true},
						TempMaxAbs:       bigquery.NullFloat64{Float64: 40.4, Valid: true},
						TempMaxAbsData:   bigquery.NullDate{Date: anchor, Valid: true},
						TempMinAbs:       bigquery.NullFloat64{Float64: 20.1, Valid: true},
						TempMinAbsData:   bigquery.NullDate{Date: anchor.AddDays(-2), Valid: true},
						PrecipMaxDia:     bigquery.NullFloat64{Float64: 28.5, Valid: true},
						PrecipMaxDiaData: bigquery.NullDate{Date: anchor.AddDays(-1), Valid: true},
					},
					{
						YearOffset:       0,
						CityName:         "São Joaquim",
						Mesoregion:       bigquery.NullString{StringVal: "Serra Catarinense", Valid: true},
						DaysCount:        7,
						TempMaxAvg:       bigquery.NullFloat64{Float64: 22.0, Valid: true},
						TempMinAvg:       bigquery.NullFloat64{Float64: 9.0, Valid: true},
						PrecipSum:        bigquery.NullFloat64{Float64: 12.0, Valid: true},
						TempMaxAbs:       bigquery.NullFloat64{Float64: 25.0, Valid: true},
						TempMaxAbsData:   bigquery.NullDate{Date: anchor, Valid: true},
						TempMinAbs:       bigquery.NullFloat64{Float64: 4.2, Valid: true},
						TempMinAbsData:   bigquery.NullDate{Date: anchor.AddDays(-3), Valid: true},
						PrecipMaxDia:     bigquery.NullFloat64{Float64: 8.0, Valid: true},
						PrecipMaxDiaData: bigquery.NullDate{Date: anchor.AddDays(-2), Valid: true},
					},
				})
			case *[]homeSerieBQRow:
				return assignSlice(dest, []homeSerieBQRow{})
			}
			return nil
		},
	}
	h := setupTestAPI(t, runner)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/home/resumo", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}
	var body HomeResumoResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if body.Picos == nil || body.Picos.Calor == nil || body.Picos.Calor.Municipio != "Botuverá" || *body.Picos.Calor.Valor != 40.4 {
		t.Fatalf("pico de calor inesperado: %+v", body.Picos)
	}
	if body.Picos.Frio == nil || body.Picos.Frio.Municipio != "São Joaquim" || *body.Picos.Frio.Valor != 4.2 {
		t.Fatalf("pico de frio inesperado: %+v", body.Picos)
	}
	if body.Picos.ChuvaDia == nil || body.Picos.ChuvaDia.Municipio != "Botuverá" || *body.Picos.ChuvaDia.Valor != 28.5 {
		t.Fatalf("pico de chuva em um dia inesperado: %+v", body.Picos)
	}
}
