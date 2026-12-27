package handlers

import (
	"fmt"
	"testing"
)

func dateInRange(dateStr, startISO, endISO string) bool {
	return dateStr >= startISO && dateStr <= endISO
}

// ValidateHomeCoerencia verifica invariantes físicos e temporais de /api/v1/home/resumo:
// 1. O maior acumulado da semana nunca pode ser menor que a maior chuva em um dia da mesma semana.
// 2. Toda data de extremo (picos e municípios) precisa cair dentro de [periodo.inicio, periodo.fim].
func ValidateHomeCoerencia(resp *HomeResumoResponse) error {
	if resp == nil || resp.Periodo == nil {
		return nil
	}
	ini, fim := resp.Periodo.Inicio, resp.Periodo.Fim

	if resp.Picos != nil {
		if resp.Picos.ChuvaAcumulada != nil && resp.Picos.ChuvaAcumulada.Valor != nil &&
			resp.Picos.ChuvaDia != nil && resp.Picos.ChuvaDia.Valor != nil {
			if *resp.Picos.ChuvaAcumulada.Valor+1e-6 < *resp.Picos.ChuvaDia.Valor {
				return fmt.Errorf("chuva acumulada semanal (%.1f) menor que maior chuva em um dia (%.1f)",
					*resp.Picos.ChuvaAcumulada.Valor, *resp.Picos.ChuvaDia.Valor)
			}
		}
		for nome, item := range map[string]*HomePicoItem{
			"calor":     resp.Picos.Calor,
			"frio":      resp.Picos.Frio,
			"chuva_dia": resp.Picos.ChuvaDia,
		} {
			if item != nil && item.Data != nil && *item.Data != "" {
				if !dateInRange(*item.Data, ini, fim) {
					return fmt.Errorf("pico %s fora da janela [%s, %s]: %s", nome, ini, fim, *item.Data)
				}
			}
		}
	}

	for _, m := range resp.Municipios {
		if m.TempMaxAbsData != nil && *m.TempMaxAbsData != "" && !dateInRange(*m.TempMaxAbsData, ini, fim) {
			return fmt.Errorf("municipio %s temp_max_abs_data %s fora de [%s, %s]", m.Nome, *m.TempMaxAbsData, ini, fim)
		}
		if m.TempMinAbsData != nil && *m.TempMinAbsData != "" && !dateInRange(*m.TempMinAbsData, ini, fim) {
			return fmt.Errorf("municipio %s temp_min_abs_data %s fora de [%s, %s]", m.Nome, *m.TempMinAbsData, ini, fim)
		}
	}
	return nil
}

// ValidateRecordesCoerencia verifica que toda data de extremo cai dentro da janela informada.
func ValidateRecordesCoerencia(resp *ExtremosRecordesResponse) error {
	if resp == nil {
		return nil
	}
	checkWin := func(label string, w *CidadeExtremosJanela) error {
		if w == nil || w.DataInicial == nil || w.DataFinal == nil {
			return nil
		}
		ini, fim := *w.DataInicial, *w.DataFinal
		for campo, dt := range map[string]*string{
			"temp_max_data":       w.TempMaxData,
			"temp_min_data":       w.TempMinData,
			"precip_max_dia_data": w.PrecipMaxDiaData,
		} {
			if dt != nil && *dt != "" && !dateInRange(*dt, ini, fim) {
				return fmt.Errorf("janela %s: %s (%s) fora de [%s, %s]", label, campo, *dt, ini, fim)
			}
		}
		return nil
	}
	if err := checkWin("ultimos_30_dias", resp.Ultimos30Dias); err != nil {
		return err
	}
	if err := checkWin("ultimos_12_meses", resp.Ultimos12Meses); err != nil {
		return err
	}
	if err := checkWin("todo_historico", resp.TodoHistorico); err != nil {
		return err
	}
	if resp.DataInicial != nil && resp.DataFinal != nil {
		ini, fim := *resp.DataInicial, *resp.DataFinal
		for cat, items := range map[string][]RecordeItem{
			"calor":     resp.Calor,
			"frio":      resp.Frio,
			"chuva_dia": resp.ChuvaDia,
		} {
			for _, it := range items {
				if it.Data != nil && *it.Data != "" && !dateInRange(*it.Data, ini, fim) {
					return fmt.Errorf("recorde %s (%s): data %s fora de [%s, %s]", cat, it.CityName, *it.Data, ini, fim)
				}
			}
		}
	}
	return nil
}

func TestCoerenciaHomeAcumuladoEDatas(t *testing.T) {
	f64 := func(v float64) *float64 { return &v }
	str := func(s string) *string { return &s }

	valido := &HomeResumoResponse{
		Periodo: &HomePeriodo{Inicio: "2026-12-20", Fim: "2026-12-26"},
		Picos: &HomePicosSemana{
			Calor:          &HomePicoItem{Valor: f64(39.4), Municipio: "Joinville", Slug: "joinville", Data: str("2026-12-26")},
			Frio:           &HomePicoItem{Valor: f64(11.2), Municipio: "Urupema", Slug: "urupema", Data: str("2026-12-21")},
			ChuvaAcumulada: &HomePicoItem{Valor: f64(98.5), Municipio: "Blumenau", Slug: "blumenau"},
			ChuvaDia:       &HomePicoItem{Valor: f64(79.6), Municipio: "Blumenau", Slug: "blumenau", Data: str("2026-12-23")},
		},
	}
	if err := ValidateHomeCoerencia(valido); err != nil {
		t.Fatalf("esperava resposta coerente, obtive erro: %v", err)
	}

	// Caso inválido: acumulado semanal (42,0 mm) menor que chuva em um único dia (79,6 mm)
	invalidoChuva := &HomeResumoResponse{
		Periodo: &HomePeriodo{Inicio: "2026-12-20", Fim: "2026-12-26"},
		Picos: &HomePicosSemana{
			ChuvaAcumulada: &HomePicoItem{Valor: f64(42.0), Municipio: "Blumenau", Slug: "blumenau"},
			ChuvaDia:       &HomePicoItem{Valor: f64(79.6), Municipio: "Blumenau", Slug: "blumenau", Data: str("2026-12-23")},
		},
	}
	if err := ValidateHomeCoerencia(invalidoChuva); err == nil {
		t.Fatal("esperava falha quando acumulado semanal < maior chuva em um dia")
	}

	// Caso inválido: data do pico fora da janela semanal
	invalidoData := &HomeResumoResponse{
		Periodo: &HomePeriodo{Inicio: "2026-12-20", Fim: "2026-12-26"},
		Picos: &HomePicosSemana{
			Calor: &HomePicoItem{Valor: f64(40.1), Municipio: "Joinville", Slug: "joinville", Data: str("2026-07-14")},
		},
	}
	if err := ValidateHomeCoerencia(invalidoData); err == nil {
		t.Fatal("esperava falha quando data do pico cai fora da janela semanal")
	}
}

func TestCoerenciaRecordesDatasDentroDaJanela(t *testing.T) {
	f64 := func(v float64) *float64 { return &v }
	str := func(s string) *string { return &s }

	valido := &ExtremosRecordesResponse{
		DataInicial: str("2021-01-01"),
		DataFinal:   str("2026-12-26"),
		Ultimos30Dias: &CidadeExtremosJanela{
			DataInicial:      str("2026-11-27"),
			DataFinal:        str("2026-12-26"),
			TempMax:          f64(36.1),
			TempMaxData:      str("2026-12-24"),
			TempMin:          f64(16.2),
			TempMinData:      str("2026-12-03"),
			PrecipMaxDia:     f64(54.0),
			PrecipMaxDiaData: str("2026-12-10"),
		},
	}
	if err := ValidateRecordesCoerencia(valido); err != nil {
		t.Fatalf("esperava recordes coerentes, obtive erro: %v", err)
	}

	// Caso inválido: janela de 30 dias (27/11 a 26/12) com extremo datado em julho
	invalido := &ExtremosRecordesResponse{
		DataInicial: str("2021-01-01"),
		DataFinal:   str("2026-12-26"),
		Ultimos30Dias: &CidadeExtremosJanela{
			DataInicial: str("2026-11-27"),
			DataFinal:   str("2026-12-26"),
			TempMin:     f64(6.5),
			TempMinData: str("2026-07-14"),
		},
	}
	if err := ValidateRecordesCoerencia(invalido); err == nil {
		t.Fatal("esperava falha quando extremo de 30 dias tem data de julho")
	}
}
