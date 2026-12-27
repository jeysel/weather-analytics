package handlers

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel/weather-analytics/api/internal/bq"
	"github.com/jeysel/weather-analytics/api/internal/slug"
)

type MesAteAgoraResumo struct {
	Inicio            string   `json:"inicio"`
	Fim               string   `json:"fim"`
	YearMonth         string   `json:"year_month"`
	MesCompleto       bool     `json:"mes_completo"`
	DiasComDado       int      `json:"dias_com_dado"`
	DiasNoPeriodo     int      `json:"dias_no_periodo"`
	Completo          bool     `json:"completo"`
	AnosComparados    []int    `json:"anos_comparados"`
	TempMaxMedia      *float64 `json:"temp_max_media"`
	TempMaxTipico     *float64 `json:"temp_max_tipico"`
	TempMaxDiferenca  *float64 `json:"temp_max_diferenca"`
	PrecipAcumulada   *float64 `json:"precip_acumulada"`
	PrecipTipico      *float64 `json:"precip_tipico"`
	PrecipDiferencaPct *float64 `json:"precip_diferenca_pct"`
}

type CidadeMesResumo struct {
	YearMonth       string   `json:"year_month"`
	DiasComDado     int      `json:"dias_com_dado"`
	DiasNoPeriodo   int      `json:"dias_no_periodo"`
	Completo        bool     `json:"completo"`
	TempMaxMedia    *float64 `json:"temp_max_media"`
	TempMinMedia    *float64 `json:"temp_min_media"`
	PrecipAcumulada *float64 `json:"precip_acumulada"`
	PrecipTipico    *float64 `json:"precip_tipico"`
	DiasChuva       int      `json:"dias_chuva"`
	TempMaxAbs      *float64 `json:"temp_max_abs"`
	TempMaxAbsData  *string  `json:"temp_max_abs_data"`
	TempMinAbs      *float64 `json:"temp_min_abs"`
	TempMinAbsData  *string  `json:"temp_min_abs_data"`
	PrecipMaxDia    *float64 `json:"precip_max_dia"`
	PrecipMaxDiaData *string `json:"precip_max_dia_data"`
}

type CidadeResumoResponse struct {
	CityName      string             `json:"city_name"`
	Slug          string             `json:"slug"`
	DataFechada   *string            `json:"data_fechada"`
	MesAteAgora   *MesAteAgoraResumo `json:"mes_ate_agora"`
	DiasSemChuva  DrySpellResult     `json:"dias_sem_chuva"`
	Meses         []CidadeMesResumo  `json:"meses"`
}

type DiasSemChuvaMunicipioRow struct {
	CityName        string   `json:"city_name"`
	Slug            string   `json:"slug"`
	Mesoregion      *string  `json:"mesoregion"`
	Dias            int      `json:"dias"`
	Minimo          bool     `json:"minimo"`
	UltimaChuvaData *string  `json:"ultima_chuva_data"`
	UltimaChuvaMM   *float64 `json:"ultima_chuva_mm"`
}

type DiasSemChuvaResponse struct {
	DataFechada *string                    `json:"data_fechada"`
	Rows        []DiasSemChuvaMunicipioRow `json:"rows"`
}

type cidadeResumoInput struct {
	City string `query:"city" required:"true" minLength:"1"`
}

type cidadeDailyBQRow struct {
	Date            bigquery.NullDate    `bigquery:"date"`
	TempMaxC        bigquery.NullFloat64 `bigquery:"temp_max_c"`
	TempMinC        bigquery.NullFloat64 `bigquery:"temp_min_c"`
	PrecipitationMM bigquery.NullFloat64 `bigquery:"precipitation_mm"`
}

type allCitiesPrecipBQRow struct {
	CityName        string               `bigquery:"city_name"`
	Mesoregion      bigquery.NullString  `bigquery:"mesoregion"`
	Date            bigquery.NullDate    `bigquery:"date"`
	PrecipitationMM bigquery.NullFloat64 `bigquery:"precipitation_mm"`
}

func (s *Service) registerCidadesResumoEDiasSemChuva(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "cidades-resumo",
		Method:      http.MethodGet,
		Path:        "/api/v1/cidades/resumo",
		Summary:     "Resumo mensal, mês até agora e dias sem chuva de um município",
		Tags:        []string{"cidades"},
	}, func(ctx context.Context, in *cidadeResumoInput) (*struct{ Body CidadeResumoResponse }, error) {
		if err := s.requireCidade(ctx, in.City); err != nil {
			return nil, err
		}
		anchorStr, anchorDate, err := s.closedAnchorDate(ctx)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body CidadeResumoResponse }{
				Body: CidadeResumoResponse{
					CityName: in.City,
					Slug:     slug.FromName(in.City),
					Meses:    []CidadeMesResumo{},
				},
			}, nil
		}

		if cached, ok := s.cidadeResumoCache.Get(*anchorStr, in.City); ok {
			return &struct{ Body CidadeResumoResponse }{Body: cached}, nil
		}

		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}

		var rows []cidadeDailyBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT date, temp_max_c, temp_min_c, precipitation_mm
			FROM %s
			WHERE city_name = @city
			  AND date <= @max_date
			ORDER BY date ASC
		`, tbl), map[string]any{"city": in.City, "max_date": anchorDate}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando histórico do município", err)
		}

		resp := buildCidadeResumoFromRows(in.City, anchorDate, rows)
		s.cidadeResumoCache.Set(*anchorStr, in.City, resp)
		return &struct{ Body CidadeResumoResponse }{Body: resp}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "precipitacao-dias-sem-chuva",
		Method:      http.MethodGet,
		Path:        "/api/v1/precipitacao/dias-sem-chuva",
		Summary:     "Dias consecutivos sem chuva (< 1 mm) para os 295 municípios",
		Tags:        []string{"precipitacao"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body DiasSemChuvaResponse }, error) {
		anchorStr, anchorDate, err := s.closedAnchorDate(ctx)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body DiasSemChuvaResponse }{
				Body: DiasSemChuvaResponse{Rows: []DiasSemChuvaMunicipioRow{}},
			}, nil
		}

		if cached, ok := s.diasSemChuvaCache.Get(*anchorStr, "all"); ok {
			return &struct{ Body DiasSemChuvaResponse }{Body: cached}, nil
		}

		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}

		// Lê janela generosa de 365 dias fechados (suficiente para qualquer estiagem em SC; se atingir a borda sem chuva,
		// ComputeDrySpell para no limite com Minimo=false apenas se for a primeira data disponível).
		var rows []allCitiesPrecipBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, mesoregion, date, precipitation_mm
			FROM %s
			WHERE date > DATE_SUB(@max_date, INTERVAL 365 DAY)
			  AND date <= @max_date
			ORDER BY city_name, date DESC
		`, tbl), map[string]any{"max_date": anchorDate}, &rows); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando dias sem chuva", err)
		}

		resp := buildDiasSemChuvaFromRows(anchorDate, rows)
		s.diasSemChuvaCache.Set(*anchorStr, "all", resp)
		return &struct{ Body DiasSemChuvaResponse }{Body: resp}, nil
	})
}

func buildCidadeResumoFromRows(cityName string, anchor civil.Date, rows []cidadeDailyBQRow) CidadeResumoResponse {
	anchorStr := anchor.String()
	precipMap := make(map[civil.Date]*float64, len(rows))
	type dayRec struct {
		maxC   *float64
		minC   *float64
		precip *float64
	}
	byDate := make(map[civil.Date]dayRec, len(rows))
	var earliest *civil.Date
	yearsSeen := make(map[int]bool)

	for _, r := range rows {
		if !r.Date.Valid {
			continue
		}
		d := r.Date.Date
		if earliest == nil || d.Before(*earliest) {
			cp := d
			earliest = &cp
		}
		yearsSeen[d.Year] = true
		p := bq.NullFloatPtr(r.PrecipitationMM)
		precipMap[d] = p
		byDate[d] = dayRec{
			maxC:   bq.NullFloatPtr(r.TempMaxC),
			minC:   bq.NullFloatPtr(r.TempMinC),
			precip: p,
		}
	}

	drySpell := ComputeDrySpell(anchor, earliest, precipMap)

	// Helper para agregar um intervalo [start, end]
	aggRange := func(start, end civil.Date) (days int, maxMean, minMean, precipSum *float64, diasChuva int, maxAbs *float64, maxAbsDate *string, minAbs *float64, minAbsDate *string, pMax *float64, pMaxDate *string) {
		var sumMax, sumMin, sumP float64
		var cntMax, cntMin, cntP int
		for d := start; !d.After(end); d = d.AddDays(1) {
			rec, ok := byDate[d]
			if !ok {
				continue
			}
			days++
			ds := d.String()
			if rec.maxC != nil {
				sumMax += *rec.maxC
				cntMax++
				// Desempate pela data mais recente (>=)
				if maxAbs == nil || *rec.maxC >= *maxAbs {
					v := round1(*rec.maxC)
					maxAbs = &v
					s := ds
					maxAbsDate = &s
				}
			}
			if rec.minC != nil {
				sumMin += *rec.minC
				cntMin++
				if minAbs == nil || *rec.minC <= *minAbs {
					v := round1(*rec.minC)
					minAbs = &v
					s := ds
					minAbsDate = &s
				}
			}
			if rec.precip != nil {
				sumP += *rec.precip
				cntP++
				if *rec.precip >= rainDayThresholdMM {
					diasChuva++
				}
				if pMax == nil || *rec.precip >= *pMax {
					v := round1(*rec.precip)
					pMax = &v
					s := ds
					pMaxDate = &s
				}
			}
		}
		if cntMax > 0 {
			v := round1(sumMax / float64(cntMax))
			maxMean = &v
		}
		if cntMin > 0 {
			v := round1(sumMin / float64(cntMin))
			minMean = &v
		}
		if cntP > 0 {
			v := round1(sumP)
			precipSum = &v
		}
		return
	}

	// 1) Mês até agora
	mStart, mEnd, mYM, mCompletoCal := MesAteAgoraBounds(anchor)
	mExpected := int(mEnd.DaysSince(mStart)) + 1
	mDays, mMaxMean, _, mPrecip, _, _, _, _, _, _, _ := aggRange(mStart, mEnd)

	var maxSamples, precipSamples []HistYearSample
	for k := 1; k <= maxHistoryYears; k++ {
		hStart := ShiftDateYears(mStart, k)
		hEnd := ShiftDateYears(mEnd, k)
		if !yearsSeen[hStart.Year] && !yearsSeen[hEnd.Year] {
			continue
		}
		hDays, hMax, _, hPrecip, _, _, _, _, _, _, _ := aggRange(hStart, hEnd)
		maxSamples = append(maxSamples, HistYearSample{Year: hStart.Year, DaysWithData: hDays, Value: hMax})
		precipSamples = append(precipSamples, HistYearSample{Year: hStart.Year, DaysWithData: hDays, Value: hPrecip})
	}
	tipMax, anosMax, compMax := ComputeHistoricalTypical(mDays, mExpected, maxSamples)
	tipPrecip, anosPrecip, _ := ComputeHistoricalTypical(mDays, mExpected, precipSamples)
	anosUsed := anosMax
	if len(anosUsed) == 0 {
		anosUsed = anosPrecip
	}

	var diffMax, diffPrecipPct *float64
	if mMaxMean != nil && tipMax != nil {
		d := round1(*mMaxMean - *tipMax)
		diffMax = &d
	}
	if mPrecip != nil && tipPrecip != nil && *tipPrecip > 0 {
		p := round1(((*mPrecip - *tipPrecip) / *tipPrecip) * 100)
		diffPrecipPct = &p
	}

	mesAteAgora := &MesAteAgoraResumo{
		Inicio:             mStart.String(),
		Fim:                mEnd.String(),
		YearMonth:          mYM,
		MesCompleto:        mCompletoCal,
		DiasComDado:        mDays,
		DiasNoPeriodo:      mExpected,
		Completo:           compMax,
		AnosComparados:     anosUsed,
		TempMaxMedia:       mMaxMean,
		TempMaxTipico:      tipMax,
		TempMaxDiferenca:   diffMax,
		PrecipAcumulada:    mPrecip,
		PrecipTipico:       tipPrecip,
		PrecipDiferencaPct: diffPrecipPct,
	}

	// 2) Últimos 12 meses (do mais antigo ao mais recente)
	meses := make([]CidadeMesResumo, 0, 12)
	for i := 11; i >= 0; i-- {
		totalMonths := anchor.Year*12 + int(anchor.Month) - 1 - i
		y := totalMonths / 12
		m := time.Month((totalMonths % 12) + 1)
		start := civil.Date{Year: y, Month: m, Day: 1}
		nextFirst, _ := nextMonthFirstDay(start)
		end := nextFirst.AddDays(-1)
		if end.After(anchor) {
			end = anchor
		}
		expected := int(end.DaysSince(start)) + 1
		days, maxMean, minMean, precipSum, diasChuva, maxAbs, maxAbsDate, minAbs, minAbsDate, pMax, pMaxDate := aggRange(start, end)

		var pSamples []HistYearSample
		for k := 1; k <= maxHistoryYears; k++ {
			hStart := ShiftDateYears(start, k)
			hEnd := ShiftDateYears(end, k)
			if !yearsSeen[hStart.Year] && !yearsSeen[hEnd.Year] {
				continue
			}
			hDays, _, _, hP, _, _, _, _, _, _, _ := aggRange(hStart, hEnd)
			pSamples = append(pSamples, HistYearSample{Year: hStart.Year, DaysWithData: hDays, Value: hP})
		}
		pTip, _, completo := ComputeHistoricalTypical(days, expected, pSamples)

		meses = append(meses, CidadeMesResumo{
			YearMonth:        start.String()[:7],
			DiasComDado:      days,
			DiasNoPeriodo:    expected,
			Completo:         completo,
			TempMaxMedia:     maxMean,
			TempMinMedia:     minMean,
			PrecipAcumulada:  precipSum,
			PrecipTipico:     pTip,
			DiasChuva:        diasChuva,
			TempMaxAbs:       maxAbs,
			TempMaxAbsData:   maxAbsDate,
			TempMinAbs:       minAbs,
			TempMinAbsData:   minAbsDate,
			PrecipMaxDia:     pMax,
			PrecipMaxDiaData: pMaxDate,
		})
	}

	return CidadeResumoResponse{
		CityName:     cityName,
		Slug:         slug.FromName(cityName),
		DataFechada:  &anchorStr,
		MesAteAgora:  mesAteAgora,
		DiasSemChuva: drySpell,
		Meses:        meses,
	}
}

func buildDiasSemChuvaFromRows(anchor civil.Date, rows []allCitiesPrecipBQRow) DiasSemChuvaResponse {
	anchorStr := anchor.String()
	byCity := make(map[string]map[civil.Date]*float64)
	mesoByCity := make(map[string]*string)
	earliestByCity := make(map[string]*civil.Date)

	for _, r := range rows {
		if !r.Date.Valid {
			continue
		}
		m := byCity[r.CityName]
		if m == nil {
			m = make(map[civil.Date]*float64)
			byCity[r.CityName] = m
		}
		d := r.Date.Date
		m[d] = bq.NullFloatPtr(r.PrecipitationMM)
		if _, ok := mesoByCity[r.CityName]; !ok && r.Mesoregion.Valid {
			s := r.Mesoregion.StringVal
			mesoByCity[r.CityName] = &s
		}
		if e := earliestByCity[r.CityName]; e == nil || d.Before(*e) {
			cp := d
			earliestByCity[r.CityName] = &cp
		}
	}

	out := make([]DiasSemChuvaMunicipioRow, 0, len(byCity))
	for city, pMap := range byCity {
		res := ComputeDrySpell(anchor, earliestByCity[city], pMap)
		out = append(out, DiasSemChuvaMunicipioRow{
			CityName:        city,
			Slug:            slug.FromName(city),
			Mesoregion:      mesoByCity[city],
			Dias:            res.Dias,
			Minimo:          res.Minimo,
			UltimaChuvaData: res.UltimaChuvaData,
			UltimaChuvaMM:   res.UltimaChuvaMM,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dias != out[j].Dias {
			return out[i].Dias > out[j].Dias
		}
		return out[i].CityName < out[j].CityName
	})

	return DiasSemChuvaResponse{
		DataFechada: &anchorStr,
		Rows:        out,
	}
}
