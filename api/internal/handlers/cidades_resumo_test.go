package handlers

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
)

func TestDiasSemChuvaParityAndEdgeCases(t *testing.T) {
	anchor := civil.Date{Year: 2026, Month: time.December, Day: 26}
	earliest := civil.Date{Year: 2026, Month: time.December, Day: 15}

	t.Run("chuva no dia fechado retorna 0", func(t *testing.T) {
		p := map[civil.Date]*float64{
			anchor: floatP(2.4),
		}
		res := ComputeDrySpell(anchor, &earliest, p)
		if res.Dias != 0 || res.Minimo || res.UltimaChuvaData == nil || *res.UltimaChuvaData != "2026-12-26" {
			t.Fatalf("inesperado com chuva no dia fechado: %+v", res)
		}
	})

	t.Run("lacuna antes da chuva para e marca minimo=true", func(t *testing.T) {
		p := map[civil.Date]*float64{
			anchor:             floatP(0.0),
			anchor.AddDays(-1): floatP(0.4),
			anchor.AddDays(-2): floatP(0.9),
			// anchor-3 ausente (lacuna)
			anchor.AddDays(-4): floatP(15.0),
		}
		res := ComputeDrySpell(anchor, &earliest, p)
		if res.Dias != 3 || !res.Minimo || res.UltimaChuvaData != nil {
			t.Fatalf("esperado 3 dias com minimo=true, obtido: %+v", res)
		}
	})

	t.Run("sem chuva em toda a serie retorna minimo=false e ultima_chuva nil", func(t *testing.T) {
		p := make(map[civil.Date]*float64)
		for d := earliest; !d.After(anchor); d = d.AddDays(1) {
			p[d] = floatP(0.2)
		}
		res := ComputeDrySpell(anchor, &earliest, p)
		wantDays := int(anchor.DaysSince(earliest)) + 1
		if res.Dias != wantDays || res.Minimo || res.UltimaChuvaData != nil {
			t.Fatalf("esperado %d dias sem lacuna, obtido: %+v", wantDays, res)
		}
	})

	t.Run("paridade exata entre ComputeDrySpell e BuildDrySpellFromSummary nos 5 cenarios", func(t *testing.T) {
		// Helper que deriva o resumo SQL equivalente a partir do mapa de precipitações da janela [earliest, anchor].
		summarize := func(anc, first civil.Date, m map[civil.Date]*float64) DrySpellSummary {
			var s DrySpellSummary
			fCopy := first
			s.FirstDate = &fCopy
			for d := first; !d.After(anc); d = d.AddDays(1) {
				v, ok := m[d]
				if !ok || v == nil {
					dc := d
					s.UltimaFaltaData = &dc
					continue
				}
				if *v >= rainDayThresholdMM {
					dc := d
					vc := *v
					s.UltimaChuvaData = &dc
					s.UltimaChuvaMM = &vc
				}
			}
			return s
		}

		cases := []struct {
			name     string
			earliest civil.Date
			precip   map[civil.Date]*float64
			wantD    int
			wantMin  bool
		}{
			{
				name:     "chuva ontem",
				earliest: anchor.AddDays(-10),
				precip: map[civil.Date]*float64{
					anchor.AddDays(-10): floatP(0), anchor.AddDays(-9): floatP(0), anchor.AddDays(-8): floatP(0),
					anchor.AddDays(-7): floatP(0), anchor.AddDays(-6): floatP(0), anchor.AddDays(-5): floatP(0),
					anchor.AddDays(-4): floatP(0), anchor.AddDays(-3): floatP(0), anchor.AddDays(-2): floatP(0),
					anchor.AddDays(-1): floatP(14.6), anchor: floatP(0.2),
				},
				wantD:   1,
				wantMin: false,
			},
			{
				name:     "sequencia longa de 24 dias",
				earliest: anchor.AddDays(-30),
				precip: func() map[civil.Date]*float64 {
					m := make(map[civil.Date]*float64)
					for d := anchor.AddDays(-30); !d.After(anchor); d = d.AddDays(1) {
						m[d] = floatP(0.0)
					}
					m[anchor.AddDays(-24)] = floatP(23.6)
					return m
				}(),
				wantD:   24,
				wantMin: false,
			},
			{
				name:     "falta de dado antes da ultima chuva nao interrompe contagem",
				earliest: anchor.AddDays(-10),
				precip: func() map[civil.Date]*float64 {
					m := make(map[civil.Date]*float64)
					for d := anchor.AddDays(-10); !d.After(anchor); d = d.AddDays(1) {
						m[d] = floatP(0.0)
					}
					delete(m, anchor.AddDays(-7)) // falta anterior à chuva de anchor-2
					m[anchor.AddDays(-2)] = floatP(8.2)
					return m
				}(),
				wantD:   2,
				wantMin: false,
			},
			{
				name:     "precipitacao nula mais recente que a ultima chuva marca minimo=true",
				earliest: anchor.AddDays(-10),
				precip: func() map[civil.Date]*float64 {
					m := make(map[civil.Date]*float64)
					for d := anchor.AddDays(-10); !d.After(anchor); d = d.AddDays(1) {
						m[d] = floatP(0.0)
					}
					m[anchor.AddDays(-6)] = floatP(18.0)
					m[anchor.AddDays(-3)] = nil // precipitação nula mais recente
					return m
				}(),
				wantD:   3,
				wantMin: true,
			},
			{
				name:     "nenhum dia de chuva na janela sem lacuna",
				earliest: anchor.AddDays(-15),
				precip: func() map[civil.Date]*float64 {
					m := make(map[civil.Date]*float64)
					for d := anchor.AddDays(-15); !d.After(anchor); d = d.AddDays(1) {
						m[d] = floatP(0.3)
					}
					return m
				}(),
				wantD:   16,
				wantMin: false,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				gotLegacy := ComputeDrySpell(anchor, &tc.earliest, tc.precip)
				gotSQL := BuildDrySpellFromSummary(anchor, summarize(anchor, tc.earliest, tc.precip))
				if gotLegacy.Dias != gotSQL.Dias || gotLegacy.Minimo != gotSQL.Minimo ||
					(gotLegacy.UltimaChuvaData == nil) != (gotSQL.UltimaChuvaData == nil) ||
					(gotLegacy.UltimaChuvaData != nil && *gotLegacy.UltimaChuvaData != *gotSQL.UltimaChuvaData) ||
					(gotLegacy.UltimaChuvaMM == nil) != (gotSQL.UltimaChuvaMM == nil) ||
					(gotLegacy.UltimaChuvaMM != nil && *gotLegacy.UltimaChuvaMM != *gotSQL.UltimaChuvaMM) {
					t.Fatalf("divergência ComputeDrySpell=%+v vs BuildDrySpellFromSummary=%+v", gotLegacy, gotSQL)
				}
				if gotSQL.Dias != tc.wantD || gotSQL.Minimo != tc.wantMin {
					t.Fatalf("esperado dias=%d minimo=%v, obtido %+v", tc.wantD, tc.wantMin, gotSQL)
				}
			})
		}

		// Valida também buildDiasSemChuvaFromSummaryRows com struct BQ
		sumRows := []drySpellSummaryBQRow{
			{
				CityName:        "Florianópolis",
				Mesoregion:      bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true},
				FirstDate:       bigquery.NullDate{Date: anchor.AddDays(-10), Valid: true},
				UltimaChuvaData: bigquery.NullDate{Date: anchor.AddDays(-5), Valid: true},
				UltimaChuvaMM:   bigquery.NullFloat64{Float64: 12.5, Valid: true},
			},
		}
		resEstado := buildDiasSemChuvaFromSummaryRows(anchor, sumRows)
		if len(resEstado.Rows) != 1 || resEstado.Rows[0].Dias != 5 || resEstado.Rows[0].Minimo {
			t.Fatalf("buildDiasSemChuvaFromSummaryRows inesperado: %+v", resEstado.Rows)
		}
	})
}

func TestAnchorCacheSingleflightCoalescesConcurrentCalls(t *testing.T) {
	var cache anchorCache[int]
	var calls atomic.Int32
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := cache.Do(context.Background(), "2026-12-26", "all", func() (int, error) {
				calls.Add(1)
				time.Sleep(25 * time.Millisecond)
				return 295, nil
			})
			if err != nil || v != 295 {
				t.Errorf("resultado inesperado: v=%d err=%v", v, err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("esperada 1 execução coalesced para 20 chamadas simultâneas, obtidas %d", calls.Load())
	}
}

func BenchmarkDiasSemChuvaMontagem295Municipios(b *testing.B) {
	anchor := civil.Date{Year: 2026, Month: time.December, Day: 26}
	first := anchor.AddDays(-364)
	rows := make([]drySpellSummaryBQRow, 295)
	for i := 0; i < 295; i++ {
		rows[i] = drySpellSummaryBQRow{
			CityName:        fmt.Sprintf("Municipio %03d", i+1),
			Mesoregion:      bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true},
			FirstDate:       bigquery.NullDate{Date: first, Valid: true},
			UltimaChuvaData: bigquery.NullDate{Date: anchor.AddDays(-(i % 25)), Valid: true},
			UltimaChuvaMM:   bigquery.NullFloat64{Float64: 14.2, Valid: true},
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := buildDiasSemChuvaFromSummaryRows(anchor, rows)
		if len(res.Rows) != 295 {
			b.Fatalf("esperado 295 linhas, obtido %d", len(res.Rows))
		}
	}
}

func TestMesAteAgoraDayOneLeapYearAndIncompleteMonth(t *testing.T) {
	t.Run("no dia 1o o dia fechado eh o ultimo dia do mes anterior completo", func(t *testing.T) {
		// Ex.: hoje eh 01/05/2026 -> ultimo dia fechado = 30/04/2026.
		anchor := civil.Date{Year: 2026, Month: time.April, Day: 30}
		ini, fim, ym, comp := MesAteAgoraBounds(anchor)
		if ini.String() != "2026-04-01" || fim.String() != "2026-04-30" || ym != "2026-04" || !comp {
			t.Fatalf("esperado mes anterior completo 2026-04, obtido %s..%s (%s, comp=%v)", ini, fim, ym, comp)
		}
	})

	t.Run("29/02 recua para 28/02 em ano nao bissexto", func(t *testing.T) {
		leap := civil.Date{Year: 2024, Month: time.February, Day: 29}
		prev := ShiftDateYears(leap, 1)
		if prev.String() != "2023-02-28" {
			t.Fatalf("esperado 2023-02-28, obtido %s", prev)
		}
		prev4 := ShiftDateYears(leap, 4)
		if prev4.String() != "2020-02-29" {
			t.Fatalf("esperado 2020-02-29, obtido %s", prev4)
		}
	})

	t.Run("virada de ano gera 12 meses continuos cruzando dezembro/janeiro", func(t *testing.T) {
		anchor := civil.Date{Year: 2026, Month: time.January, Day: 5}
		res := buildCidadeResumoFromRows("Timbó", anchor, nil)
		if len(res.Meses) != 12 {
			t.Fatalf("esperado 12 meses, obtido %d", len(res.Meses))
		}
		if res.Meses[0].YearMonth != "2025-02" || res.Meses[11].YearMonth != "2026-01" {
			t.Fatalf("janela 12m incorreta na virada de ano: %s .. %s", res.Meses[0].YearMonth, res.Meses[11].YearMonth)
		}
		// Municipio sem historico (Timbó): tipicos nulos e sem crash
		if res.MesAteAgora.TempMaxTipico != nil || res.MesAteAgora.PrecipTipico != nil {
			t.Fatalf("sem historico deve devolver tipicos nulos: %+v", res.MesAteAgora)
		}
	})

	t.Run("mes com menos de 90% dos dias fica incompleto e sem comparacao com tipico", func(t *testing.T) {
		anchor := civil.Date{Year: 2026, Month: time.December, Day: 26}
		// Apenas 10 dias em novembro de 2026 (33% < 90%), mesmo com 4 anos completos anteriores.
		var rows []cidadeDailyBQRow
		for y := 2022; y <= 2025; y++ {
			for day := 1; day <= 30; day++ {
				rows = append(rows, cidadeDailyBQRow{
					Date:            bigquery.NullDate{Date: civil.Date{Year: y, Month: time.November, Day: day}, Valid: true},
					TempMaxC:        bigquery.NullFloat64{Float64: 26.0, Valid: true},
					TempMinC:        bigquery.NullFloat64{Float64: 17.0, Valid: true},
					PrecipitationMM: bigquery.NullFloat64{Float64: 4.0, Valid: true},
				})
			}
		}
		for day := 1; day <= 10; day++ {
			rows = append(rows, cidadeDailyBQRow{
				Date:            bigquery.NullDate{Date: civil.Date{Year: 2026, Month: time.November, Day: day}, Valid: true},
				TempMaxC:        bigquery.NullFloat64{Float64: 27.0, Valid: true},
				TempMinC:        bigquery.NullFloat64{Float64: 18.0, Valid: true},
				PrecipitationMM: bigquery.NullFloat64{Float64: 2.0, Valid: true},
			})
		}
		res := buildCidadeResumoFromRows("Florianópolis", anchor, rows)
		var nov *CidadeMesResumo
		for i := range res.Meses {
			if res.Meses[i].YearMonth == "2026-11" {
				nov = &res.Meses[i]
				break
			}
		}
		if nov == nil {
			t.Fatal("mês 2026-11 não encontrado")
		}
		if nov.Completo {
			t.Fatalf("mês com 10/30 dias não pode ser marcado completo: %+v", nov)
		}
		if nov.PrecipTipico != nil {
			t.Fatalf("mês incompleto não pode ter típico para comparação: %+v", nov)
		}
	})
}
