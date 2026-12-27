package handlers

import (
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
			anchor:            floatP(0.0),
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

	t.Run("paridade exata entre cidades/resumo e precipitacao/dias-sem-chuva", func(t *testing.T) {
		dailyRows := []cidadeDailyBQRow{
			{Date: bigquery.NullDate{Date: anchor.AddDays(-5), Valid: true}, PrecipitationMM: bigquery.NullFloat64{Float64: 12.5, Valid: true}},
			{Date: bigquery.NullDate{Date: anchor.AddDays(-4), Valid: true}, PrecipitationMM: bigquery.NullFloat64{Float64: 0.0, Valid: true}},
			{Date: bigquery.NullDate{Date: anchor.AddDays(-3), Valid: true}, PrecipitationMM: bigquery.NullFloat64{Float64: 0.5, Valid: true}},
			{Date: bigquery.NullDate{Date: anchor.AddDays(-2), Valid: true}, PrecipitationMM: bigquery.NullFloat64{Float64: 0.0, Valid: true}},
			{Date: bigquery.NullDate{Date: anchor.AddDays(-1), Valid: true}, PrecipitationMM: bigquery.NullFloat64{Float64: 0.8, Valid: true}},
			{Date: bigquery.NullDate{Date: anchor, Valid: true}, PrecipitationMM: bigquery.NullFloat64{Float64: 0.0, Valid: true}},
		}
		allRows := make([]allCitiesPrecipBQRow, 0, len(dailyRows))
		for _, r := range dailyRows {
			allRows = append(allRows, allCitiesPrecipBQRow{
				CityName:        "Florianópolis",
				Mesoregion:      bigquery.NullString{StringVal: "Grande Florianópolis", Valid: true},
				Date:            r.Date,
				PrecipitationMM: r.PrecipitationMM,
			})
		}

		resCidade := buildCidadeResumoFromRows("Florianópolis", anchor, dailyRows).DiasSemChuva
		resEstado := buildDiasSemChuvaFromRows(anchor, allRows)
		if len(resEstado.Rows) != 1 {
			t.Fatalf("esperado 1 município, obtido %d", len(resEstado.Rows))
		}
		r := resEstado.Rows[0]
		if resCidade.Dias != r.Dias || resCidade.Minimo != r.Minimo ||
			(resCidade.UltimaChuvaData == nil) != (r.UltimaChuvaData == nil) ||
			(resCidade.UltimaChuvaData != nil && *resCidade.UltimaChuvaData != *r.UltimaChuvaData) {
			t.Fatalf("divergência entre endpoints: cidade=%+v vs estado=%+v", resCidade, r)
		}
		if resCidade.Dias != 5 || resCidade.Minimo {
			t.Fatalf("esperado 5 dias exatos sem chuva, obtido %+v", resCidade)
		}
	})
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
