package handlers

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel/weather-analytics/api/internal/bq"
	"github.com/jeysel/weather-analytics/api/internal/slug"
)

const (
	homeWindowDays       = 7
	homeSerieDays        = 30
	homeMinCoverageRatio = 0.90
	homeMinHistoryYears  = 3
	homeMaxHistoryYears  = 10
)

type HomePeriodo struct {
	Inicio string `json:"inicio"`
	Fim    string `json:"fim"`
}

type HomeManchete struct {
	Tipo   string `json:"tipo"`
	Titulo string `json:"titulo"`
	Texto  string `json:"texto"`
}

type HomeMetricaEstado struct {
	Atual        *float64 `json:"atual"`
	Tipico       *float64 `json:"tipico"`
	Diferenca    *float64 `json:"diferenca"`
	DiferencaPct *float64 `json:"diferenca_pct,omitempty"`
}

type HomeEstadoResumo struct {
	TempMaxMedia HomeMetricaEstado `json:"temp_max_media"`
	TempMinMedia HomeMetricaEstado `json:"temp_min_media"`
	PrecipMedia  HomeMetricaEstado `json:"precip_media"`
}

type HomePicoItem struct {
	Valor     *float64 `json:"valor"`
	Municipio string   `json:"municipio"`
	Slug      string   `json:"slug"`
	Data      *string  `json:"data,omitempty"`
}

type HomePicosSemana struct {
	Calor          *HomePicoItem `json:"calor,omitempty"`
	Frio           *HomePicoItem `json:"frio,omitempty"`
	ChuvaAcumulada *HomePicoItem `json:"chuva_acumulada,omitempty"`
	ChuvaDia       *HomePicoItem `json:"chuva_dia,omitempty"`
}

type HomeMunicipioItem struct {
	Nome             string   `json:"nome"`
	Slug             string   `json:"slug"`
	Macrorregiao     string   `json:"macrorregiao"`
	TempMaxMedia     *float64 `json:"temp_max_media"`
	TempMaxTipica    *float64 `json:"temp_max_tipica"`
	DiferencaTempMax *float64 `json:"diferenca_temp_max"`
	TempMaxUltimoDia   *float64 `json:"temp_max_ultimo_dia"`
	PrecipSemana       *float64 `json:"precip_semana"`
	PrecipSemanaTipica *float64 `json:"precip_semana_tipica,omitempty"`
	TempMaxAbs         *float64 `json:"temp_max_abs,omitempty"`
	TempMaxAbsData   *string  `json:"temp_max_abs_data,omitempty"`
	TempMinAbs       *float64 `json:"temp_min_abs,omitempty"`
	TempMinAbsData   *string  `json:"temp_min_abs_data,omitempty"`
}

type HomeMacrorregiaoItem struct {
	Macrorregiao string   `json:"macrorregiao"`
	Atual        *float64 `json:"atual"`
	Tipica       *float64 `json:"tipica"`
	Diferenca    *float64 `json:"diferenca"`
}

type HomeSerieItem struct {
	Date      string   `json:"date"`
	Atual     *float64 `json:"atual"`
	HistMin   *float64 `json:"hist_min"`
	HistMax   *float64 `json:"hist_max"`
	HistMedia *float64 `json:"hist_media"`
}

type HomeResumoResponse struct {
	Periodo        *HomePeriodo           `json:"periodo"`
	AnosComparados []int                  `json:"anos_comparados"`
	SemanaCompleta bool                   `json:"semana_completa"`
	Manchete       HomeManchete           `json:"manchete"`
	SubtituloSerie string                 `json:"subtitulo_serie"`
	SubtituloMacro string                 `json:"subtitulo_macrorregioes"`
	Estado         HomeEstadoResumo       `json:"estado"`
	Picos          *HomePicosSemana       `json:"picos,omitempty"`
	Municipios     []HomeMunicipioItem    `json:"municipios"`
	Macrorregioes  []HomeMacrorregiaoItem `json:"macrorregioes"`
	Serie          []HomeSerieItem        `json:"serie"`
}

type homeFlight struct {
	done chan struct{}
	resp *HomeResumoResponse
	err  error
}

type homeWeekBQRow struct {
	YearOffset       int64                `bigquery:"year_offset"`
	CityName         string               `bigquery:"city_name"`
	Mesoregion       bigquery.NullString  `bigquery:"mesoregion"`
	DaysCount        int64                `bigquery:"days_count"`
	TempMaxAvg       bigquery.NullFloat64 `bigquery:"temp_max_avg"`
	TempMinAvg       bigquery.NullFloat64 `bigquery:"temp_min_avg"`
	PrecipSum        bigquery.NullFloat64 `bigquery:"precip_sum"`
	TempMaxUltimoDia bigquery.NullFloat64 `bigquery:"temp_max_ultimo_dia"`
	TempMaxAbs       bigquery.NullFloat64 `bigquery:"temp_max_abs"`
	TempMaxAbsData   bigquery.NullDate    `bigquery:"temp_max_abs_data"`
	TempMinAbs       bigquery.NullFloat64 `bigquery:"temp_min_abs"`
	TempMinAbsData   bigquery.NullDate    `bigquery:"temp_min_abs_data"`
	PrecipMaxDia     bigquery.NullFloat64 `bigquery:"precip_max_dia"`
	PrecipMaxDiaData bigquery.NullDate    `bigquery:"precip_max_dia_data"`
}

type homeSerieBQRow struct {
	CurrentDate bigquery.NullDate    `bigquery:"current_date"`
	YearOffset  int64                `bigquery:"year_offset"`
	TempMaxAvg  bigquery.NullFloat64 `bigquery:"temp_max_avg"`
}

// HomeHeadlineInput reúne os valores agregados da semana atual e dos anos comparados
// para geração determinística da manchete da Home (spec 041).
type HomeHeadlineInput struct {
	SemanaCompleta bool
	AnosComparados []int
	TempMaxAtual   *float64
	TempMaxTipico  *float64
	TempMaxPorAno  map[int]float64
	PrecipAtual    *float64
	PrecipTipico   *float64
	PrecipPorAno   map[int]float64
}

func fmtPT1(v float64) string {
	return strings.ReplaceAll(fmt.Sprintf("%.1f", v), ".", ",")
}

// BuildHomeHeadline gera a manchete da Home por regras puras e testáveis (spec 041):
// 1. Semana atual incompleta (< 90% dos municípios-dia) -> neutra informando incompletude.
// 2. Mais quente ou mais fria que todos os anos comparados, com diferença >= 2,0 °C.
// 3. Mais chuvosa (>= 2x típica) ou mais seca (<= 0,5x típica) que todos os anos comparados.
// 4. Neutra: "Semana dentro do esperado para a época".
func BuildHomeHeadline(in HomeHeadlineInput) HomeManchete {
	if !in.SemanaCompleta {
		return HomeManchete{
			Tipo:   "incompleta",
			Titulo: "Dados incompletos na última semana",
			Texto:  "Menos de 90% dos municípios-dia esperados foram registrados nos últimos 7 dias fechados. Os indicadores exibem apenas os dados disponíveis.",
		}
	}
	if len(in.AnosComparados) < homeMinHistoryYears {
		return HomeManchete{
			Tipo:   "neutra",
			Titulo: "Panorama da última semana em Santa Catarina",
			Texto:  "Ainda não há pelo menos três anos completos na mesma semana do calendário para comparação histórica.",
		}
	}

	anos := append([]int(nil), in.AnosComparados...)
	sort.Ints(anos)
	primeiroAno := anos[0]

	if in.TempMaxAtual != nil && in.TempMaxTipico != nil && len(in.TempMaxPorAno) == len(anos) {
		atual := *in.TempMaxAtual
		tipico := *in.TempMaxTipico
		diff := round1(atual - tipico)

		allHotter := true
		allColder := true
		for _, yr := range anos {
			v := in.TempMaxPorAno[yr]
			if !(atual > v) {
				allHotter = false
			}
			if !(atual < v) {
				allColder = false
			}
		}
		if allHotter && diff >= 2.0 {
			return HomeManchete{
				Tipo:   "calor",
				Titulo: fmt.Sprintf("A semana foi a mais quente desde %d", primeiroAno),
				Texto:  fmt.Sprintf("A máxima média chegou a %s\u00A0°C, %s\u00A0°C acima da mesma semana nos anos anteriores.", fmtPT1(atual), fmtPT1(diff)),
			}
		}
		if allColder && diff <= -2.0 {
			return HomeManchete{
				Tipo:   "frio",
				Titulo: fmt.Sprintf("A semana foi a mais fria desde %d", primeiroAno),
				Texto:  fmt.Sprintf("A máxima média ficou em %s\u00A0°C, %s\u00A0°C abaixo da mesma semana nos anos anteriores.", fmtPT1(atual), fmtPT1(math.Abs(diff))),
			}
		}
	}

	if in.PrecipAtual != nil && in.PrecipTipico != nil && *in.PrecipTipico > 0 && len(in.PrecipPorAno) == len(anos) {
		atual := *in.PrecipAtual
		tipico := *in.PrecipTipico

		allWetter := true
		allDrier := true
		for _, yr := range anos {
			v := in.PrecipPorAno[yr]
			if !(atual > v) {
				allWetter = false
			}
			if !(atual < v) {
				allDrier = false
			}
		}
		if allWetter && atual >= 2.0*tipico {
			return HomeManchete{
				Tipo:   "chuva",
				Titulo: fmt.Sprintf("A semana foi a mais chuvosa desde %d", primeiroAno),
				Texto:  fmt.Sprintf("A chuva média por município chegou a %s\u00A0mm, mais que o dobro dos %s\u00A0mm típicos da mesma semana.", fmtPT1(atual), fmtPT1(tipico)),
			}
		}
		if allDrier && atual <= 0.5*tipico {
			return HomeManchete{
				Tipo:   "seca",
				Titulo: fmt.Sprintf("A semana foi a mais seca desde %d", primeiroAno),
				Texto:  fmt.Sprintf("A chuva média por município ficou em %s\u00A0mm, menos da metade dos %s\u00A0mm típicos da mesma semana.", fmtPT1(atual), fmtPT1(tipico)),
			}
		}
	}

	texto := "Os indicadores de temperatura e chuva permaneceram próximos à faixa estimada nos anos anteriores."
	if in.TempMaxAtual != nil && in.TempMaxTipico != nil {
		texto = fmt.Sprintf("A máxima média foi de %s\u00A0°C, próxima dos %s\u00A0°C estimados na mesma semana desde %d.", fmtPT1(*in.TempMaxAtual), fmtPT1(*in.TempMaxTipico), primeiroAno)
	}
	return HomeManchete{
		Tipo:   "neutra",
		Titulo: "Semana dentro do esperado para a época",
		Texto:  texto,
	}
}

// BuildHomeSubtitles gera subtítulos condicionais para a série de 30 dias e
// para o bloco de macrorregiões: conclusivo apenas se a regra for verdadeira.
func BuildHomeSubtitles(serie []HomeSerieItem, macros []HomeMacrorregiaoItem, anos []int) (string, string) {
	serieTitle := "Máxima média diária nos últimos 30 dias"
	if len(anos) >= homeMinHistoryYears && len(serie) > 0 {
		// Conta dias consecutivos no final da série acima do máximo ou abaixo do mínimo histórico.
		aboveRun := 0
		for i := len(serie) - 1; i >= 0; i-- {
			pt := serie[i]
			if pt.Atual != nil && pt.HistMax != nil && *pt.Atual > *pt.HistMax {
				aboveRun++
			} else {
				break
			}
		}
		belowRun := 0
		for i := len(serie) - 1; i >= 0; i-- {
			pt := serie[i]
			if pt.Atual != nil && pt.HistMin != nil && *pt.Atual < *pt.HistMin {
				belowRun++
			} else {
				break
			}
		}
		if aboveRun >= 3 {
			serieTitle = fmt.Sprintf("Nos últimos %d dias, cada dia superou os anos anteriores", aboveRun)
		} else if belowRun >= 3 {
			serieTitle = fmt.Sprintf("Nos últimos %d dias, cada dia ficou abaixo dos anos anteriores", belowRun)
		}
	}

	macroTitle := "Máxima média da semana por macrorregião"
	if len(anos) >= homeMinHistoryYears && len(macros) >= 2 {
		diffByName := make(map[string]float64, len(macros))
		for _, m := range macros {
			if m.Diferenca != nil {
				diffByName[m.Macrorregiao] = *m.Diferenca
			}
		}

		// Regra de grupos: só cita "litoral e Vale" vs "Oeste" se TODAS as regiões
		// citadas superarem TODAS as do outro grupo (com aquecimento relevante).
		litoralVale := []string{
			"Grande Florianópolis",
			"Vale do Itajaí",
			"Foz do Rio Itajaí / Nordeste",
			"Sul Catarinense",
		}
		oeste := []string{"Grande Oeste", "Meio Oeste"}

		minLitoral, okLit := math.Inf(1), true
		for _, name := range litoralVale {
			v, ok := diffByName[name]
			if !ok {
				okLit = false
				break
			}
			if v < minLitoral {
				minLitoral = v
			}
		}
		maxOeste, okOes := math.Inf(-1), true
		for _, name := range oeste {
			v, ok := diffByName[name]
			if !ok {
				okOes = false
				break
			}
			if v > maxOeste {
				maxOeste = v
			}
		}

		if okLit && okOes && minLitoral > maxOeste && minLitoral >= 1.5 {
			macroTitle = "O litoral e o Vale esquentaram mais que o Oeste"
		}
	}

	return serieTitle, macroTitle
}

func (s *Service) registerHome(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "home-resumo",
		Method:      http.MethodGet,
		Path:        "/api/v1/home/resumo",
		Summary:     "Resumo da semana fechada com comparação histórica para a Home",
		Tags:        []string{"home"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body HomeResumoResponse }, error) {
		resp, err := s.getHomeResumoCached(ctx)
		if err != nil {
			return nil, err
		}
		return &struct{ Body HomeResumoResponse }{Body: *resp}, nil
	})
}

func (s *Service) getHomeResumoCached(ctx context.Context) (*HomeResumoResponse, error) {
	anchorStr, anchorDate, err := s.closedAnchorDate(ctx)
	if err != nil {
		return nil, err
	}
	if anchorStr == nil {
		return emptyHomeResumo(), nil
	}
	key := *anchorStr

	s.homeMu.Lock()
	if s.homeCacheVal != nil && s.homeCacheKey == key {
		val := s.homeCacheVal
		s.homeMu.Unlock()
		return val, nil
	}
	if s.homeInFlight != nil && s.homeCacheKey == key {
		fl := s.homeInFlight
		s.homeMu.Unlock()
		select {
		case <-fl.done:
			return fl.resp, fl.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	fl := &homeFlight{done: make(chan struct{})}
	s.homeCacheKey = key
	s.homeInFlight = fl
	s.homeMu.Unlock()

	resp, err := s.computeHomeResumo(ctx, anchorDate)

	s.homeMu.Lock()
	fl.resp = resp
	fl.err = err
	if err == nil && resp != nil {
		s.homeCacheVal = resp
	}
	close(fl.done)
	if s.homeInFlight == fl {
		s.homeInFlight = nil
	}
	s.homeMu.Unlock()

	return resp, err
}

func emptyHomeResumo() *HomeResumoResponse {
	return &HomeResumoResponse{
		Periodo:        nil,
		AnosComparados: []int{},
		SemanaCompleta: false,
		Manchete: HomeManchete{
			Tipo:   "vazio",
			Titulo: "Sem dados fechados disponíveis",
			Texto:  "A base diária ainda não possui registros fechados para compor o resumo da semana.",
		},
		SubtituloSerie: "Máxima média diária nos últimos 30 dias",
		SubtituloMacro: "Máxima média da semana por macrorregião",
		Municipios:     []HomeMunicipioItem{},
		Macrorregioes:  []HomeMacrorregiaoItem{},
		Serie:          []HomeSerieItem{},
	}
}

func (s *Service) computeHomeResumo(ctx context.Context, anchorDate civil.Date) (*HomeResumoResponse, error) {
	minStr, err := s.bq.MinDate(ctx, tableDaily)
	if err != nil {
		return nil, huma.Error500InternalServerError("erro consultando min_date", err)
	}
	maxK := 0
	if minStr != nil {
		if minDate, parseErr := bq.ParseCivilDate(*minStr); parseErr == nil {
			diffYears := anchorDate.Year - minDate.Year
			if diffYears > 0 {
				if diffYears > homeMaxHistoryYears {
					diffYears = homeMaxHistoryYears
				}
				maxK = diffYears
			}
		}
	}

	cidadesList, err := s.getCidadesList(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("erro consultando cidades", err)
	}

	tbl, err := s.bq.Tbl(tableDaily, false)
	if err != nil {
		return nil, huma.Error500InternalServerError("erro montando tabela", err)
	}

	// Consulta 1: janela de 7 dias fechados no ano atual (offset 0) e nos anos anteriores (1..maxK).
	// Usa DATE_SUB(..., INTERVAL k YEAR) tratando virada de ano e 29/02 sem duplicar datas.
	var weekRows []homeWeekBQRow
	weekSQL := fmt.Sprintf(`
		WITH target_dates AS (
		  SELECT DISTINCT
		    year_offset,
		    DATE_SUB(DATE_SUB(@max_date, INTERVAL day_offset DAY), INTERVAL year_offset YEAR) AS target_date
		  FROM UNNEST(GENERATE_ARRAY(0, @max_k)) AS year_offset
		  CROSS JOIN UNNEST(GENERATE_ARRAY(0, 6)) AS day_offset
		)
		SELECT
		  t.year_offset,
		  f.city_name,
		  ANY_VALUE(f.mesoregion) AS mesoregion,
		  COUNT(DISTINCT f.date) AS days_count,
		  AVG(f.temp_max_c) AS temp_max_avg,
		  AVG(f.temp_min_c) AS temp_min_avg,
		  SUM(f.precipitation_mm) AS precip_sum,
		  MAX(IF(f.date = @max_date, f.temp_max_c, NULL)) AS temp_max_ultimo_dia,
		  ROUND(ARRAY_AGG(f.temp_max_c IGNORE NULLS ORDER BY f.temp_max_c DESC, f.date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_max_abs,
		  ARRAY_AGG(IF(f.temp_max_c IS NOT NULL, f.date, NULL) IGNORE NULLS ORDER BY f.temp_max_c DESC, f.date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_max_abs_data,
		  ROUND(ARRAY_AGG(f.temp_min_c IGNORE NULLS ORDER BY f.temp_min_c ASC, f.date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_min_abs,
		  ARRAY_AGG(IF(f.temp_min_c IS NOT NULL, f.date, NULL) IGNORE NULLS ORDER BY f.temp_min_c ASC, f.date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_min_abs_data,
		  ROUND(ARRAY_AGG(f.precipitation_mm IGNORE NULLS ORDER BY f.precipitation_mm DESC, f.date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS precip_max_dia,
		  ARRAY_AGG(IF(f.precipitation_mm IS NOT NULL, f.date, NULL) IGNORE NULLS ORDER BY f.precipitation_mm DESC, f.date DESC LIMIT 1)[SAFE_OFFSET(0)] AS precip_max_dia_data
		FROM target_dates t
		JOIN %s f ON f.date = t.target_date
		WHERE f.date <= @max_date
		GROUP BY t.year_offset, f.city_name
	`, tbl)
	if err := s.bq.QueryInto(bq.WithQueryOp(ctx, "home_week"), weekSQL, map[string]any{
		"max_date": anchorDate,
		"max_k":    int64(maxK),
	}, &weekRows); err != nil {
		return nil, huma.Error500InternalServerError("erro consultando resumo semanal da Home", err)
	}

	if len(weekRows) == 0 {
		return emptyHomeResumo(), nil
	}

	// Organiza por offset de ano.
	byOffset := make(map[int64][]homeWeekBQRow)
	daysByOffset := make(map[int64]int64)
	for _, r := range weekRows {
		byOffset[r.YearOffset] = append(byOffset[r.YearOffset], r)
		daysByOffset[r.YearOffset] += r.DaysCount
	}

	expectedCities := len(cidadesList)
	if expectedCities == 0 {
		expectedCities = len(byOffset[0])
	}
	expectedCityDays := float64(expectedCities * homeWindowDays)
	semanaCompleta := expectedCityDays > 0 && float64(daysByOffset[0]) >= homeMinCoverageRatio*expectedCityDays

	// Seleciona anos anteriores com >= 90% dos municípios-dia esperados.
	validOffsets := make([]int64, 0, maxK)
	anosComparados := make([]int, 0, maxK)
	for k := int64(1); k <= int64(maxK); k++ {
		if expectedCityDays > 0 && float64(daysByOffset[k]) >= homeMinCoverageRatio*expectedCityDays {
			validOffsets = append(validOffsets, k)
			anosComparados = append(anosComparados, anchorDate.Year-int(k))
		}
	}
	hasHistory := len(validOffsets) >= homeMinHistoryYears
	if !hasHistory {
		validOffsets = nil
		anosComparados = []int{}
	} else {
		sort.Ints(anosComparados)
	}

	// Mapa city -> offset -> row
	cityData := make(map[string]map[int64]homeWeekBQRow)
	for _, r := range weekRows {
		if cityData[r.CityName] == nil {
			cityData[r.CityName] = make(map[int64]homeWeekBQRow)
		}
		cityData[r.CityName][r.YearOffset] = r
	}

	// Cidades comparáveis: presentes na semana atual e em todos os anos comparados usados (REQ-3).
	comparableCities := make(map[string]bool)
	for _, cur := range byOffset[0] {
		if !hasHistory {
			comparableCities[cur.CityName] = true
			continue
		}
		okAll := true
		for _, k := range validOffsets {
			if _, ok := cityData[cur.CityName][k]; !ok {
				okAll = false
				break
			}
		}
		if okAll {
			comparableCities[cur.CityName] = true
		}
	}

	// Agregação estadual apenas sobre cidades comparáveis.
	avgMetricForOffset := func(offset int64, extract func(homeWeekBQRow) (float64, bool)) *float64 {
		var sum float64
		var count int
		for _, r := range byOffset[offset] {
			if !comparableCities[r.CityName] {
				continue
			}
			if v, ok := extract(r); ok {
				sum += v
				count++
			}
		}
		if count == 0 {
			return nil
		}
		res := round1(sum / float64(count))
		return &res
	}

	extractMax := func(r homeWeekBQRow) (float64, bool) { return r.TempMaxAvg.Float64, r.TempMaxAvg.Valid }
	extractMin := func(r homeWeekBQRow) (float64, bool) { return r.TempMinAvg.Float64, r.TempMinAvg.Valid }
	extractPrecip := func(r homeWeekBQRow) (float64, bool) { return r.PrecipSum.Float64, r.PrecipSum.Valid }

	curMax := avgMetricForOffset(0, extractMax)
	curMin := avgMetricForOffset(0, extractMin)
	curPrecip := avgMetricForOffset(0, extractPrecip)

	tempMaxPorAno := make(map[int]float64)
	precipPorAno := make(map[int]float64)
	var histMaxVals, histMinVals, histPrecipVals []float64
	if hasHistory {
		for _, k := range validOffsets {
			yr := anchorDate.Year - int(k)
			if v := avgMetricForOffset(k, extractMax); v != nil {
				histMaxVals = append(histMaxVals, *v)
				tempMaxPorAno[yr] = *v
			}
			if v := avgMetricForOffset(k, extractMin); v != nil {
				histMinVals = append(histMinVals, *v)
			}
			if v := avgMetricForOffset(k, extractPrecip); v != nil {
				histPrecipVals = append(histPrecipVals, *v)
				precipPorAno[yr] = *v
			}
		}
	}

	meanSlice := func(vals []float64) *float64 {
		if len(vals) == 0 {
			return nil
		}
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		m := round1(sum / float64(len(vals)))
		return &m
	}

	diffPtr := func(a, b *float64) *float64 {
		if a == nil || b == nil {
			return nil
		}
		d := round1(*a - *b)
		return &d
	}

	tipMax := meanSlice(histMaxVals)
	tipMin := meanSlice(histMinVals)
	tipPrecip := meanSlice(histPrecipVals)

	var precipPct *float64
	if curPrecip != nil && tipPrecip != nil && *tipPrecip > 0 {
		p := math.Round(((*curPrecip - *tipPrecip) / *tipPrecip) * 100)
		precipPct = &p
	}

	estado := HomeEstadoResumo{
		TempMaxMedia: HomeMetricaEstado{Atual: curMax, Tipico: tipMax, Diferenca: diffPtr(curMax, tipMax)},
		TempMinMedia: HomeMetricaEstado{Atual: curMin, Tipico: tipMin, Diferenca: diffPtr(curMin, tipMin)},
		PrecipMedia:  HomeMetricaEstado{Atual: curPrecip, Tipico: tipPrecip, Diferenca: diffPtr(curPrecip, tipPrecip), DiferencaPct: precipPct},
	}

	// Lista de municípios da semana atual + picos da semana (spec 044).
	municipios := make([]HomeMunicipioItem, 0, len(byOffset[0]))
	macroCur := make(map[string][]float64)
	macroHist := make(map[string][]float64)
	picos := &HomePicosSemana{}

	for _, cur := range byOffset[0] {
		macroName := cur.Mesoregion.StringVal
		citySlug := slug.FromName(cur.CityName)
		var curMaxCity, curLastDay, curPrecipCity *float64
		if cur.TempMaxAvg.Valid {
			v := round1(cur.TempMaxAvg.Float64)
			curMaxCity = &v
		}
		if cur.TempMaxUltimoDia.Valid {
			v := round1(cur.TempMaxUltimoDia.Float64)
			curLastDay = &v
		}
		if cur.PrecipSum.Valid {
			v := round1(cur.PrecipSum.Float64)
			curPrecipCity = &v
			if picos.ChuvaAcumulada == nil || v > *picos.ChuvaAcumulada.Valor {
				val := v
				picos.ChuvaAcumulada = &HomePicoItem{Valor: &val, Municipio: cur.CityName, Slug: citySlug}
			}
		}

		maxAbs := bq.NullFloatPtr(cur.TempMaxAbs)
		maxAbsDate := bq.NullDatePtr(cur.TempMaxAbsData)
		if maxAbs != nil {
			val := round1(*maxAbs)
			maxAbs = &val
			if picos.Calor == nil || val > *picos.Calor.Valor ||
				(val == *picos.Calor.Valor && maxAbsDate != nil && (picos.Calor.Data == nil || *maxAbsDate > *picos.Calor.Data)) {
				v := val
				picos.Calor = &HomePicoItem{Valor: &v, Municipio: cur.CityName, Slug: citySlug, Data: maxAbsDate}
			}
		}

		minAbs := bq.NullFloatPtr(cur.TempMinAbs)
		minAbsDate := bq.NullDatePtr(cur.TempMinAbsData)
		if minAbs != nil {
			val := round1(*minAbs)
			minAbs = &val
			if picos.Frio == nil || val < *picos.Frio.Valor ||
				(val == *picos.Frio.Valor && minAbsDate != nil && (picos.Frio.Data == nil || *minAbsDate > *picos.Frio.Data)) {
				v := val
				picos.Frio = &HomePicoItem{Valor: &v, Municipio: cur.CityName, Slug: citySlug, Data: minAbsDate}
			}
		}

		if cur.PrecipMaxDia.Valid && cur.PrecipMaxDia.Float64 > 0 {
			val := round1(cur.PrecipMaxDia.Float64)
			pDate := bq.NullDatePtr(cur.PrecipMaxDiaData)
			if picos.ChuvaDia == nil || val > *picos.ChuvaDia.Valor ||
				(val == *picos.ChuvaDia.Valor && pDate != nil && (picos.ChuvaDia.Data == nil || *pDate > *picos.ChuvaDia.Data)) {
				v := val
				picos.ChuvaDia = &HomePicoItem{Valor: &v, Municipio: cur.CityName, Slug: citySlug, Data: pDate}
			}
		}

		var tipCity, tipPrecipCity *float64
		if hasHistory && comparableCities[cur.CityName] {
			var hVals, hPrecipVals []float64
			for _, k := range validOffsets {
				if hr, ok := cityData[cur.CityName][k]; ok {
					if hr.TempMaxAvg.Valid {
						hVals = append(hVals, hr.TempMaxAvg.Float64)
					}
					if hr.PrecipSum.Valid {
						hPrecipVals = append(hPrecipVals, hr.PrecipSum.Float64)
					}
				}
			}
			tipCity = meanSlice(hVals)
			tipPrecipCity = meanSlice(hPrecipVals)
			if macroName != "" && curMaxCity != nil && tipCity != nil {
				macroCur[macroName] = append(macroCur[macroName], cur.TempMaxAvg.Float64)
				macroHist[macroName] = append(macroHist[macroName], *tipCity)
			}
		} else if macroName != "" && curMaxCity != nil {
			macroCur[macroName] = append(macroCur[macroName], cur.TempMaxAvg.Float64)
		}

		municipios = append(municipios, HomeMunicipioItem{
			Nome:               cur.CityName,
			Slug:               citySlug,
			Macrorregiao:       macroName,
			TempMaxMedia:       curMaxCity,
			TempMaxTipica:      tipCity,
			DiferencaTempMax:   diffPtr(curMaxCity, tipCity),
			TempMaxUltimoDia:   curLastDay,
			PrecipSemana:       curPrecipCity,
			PrecipSemanaTipica: tipPrecipCity,
			TempMaxAbs:         maxAbs,
			TempMaxAbsData:     maxAbsDate,
			TempMinAbs:         minAbs,
			TempMinAbsData:     minAbsDate,
		})
	}
	sort.Slice(municipios, func(i, j int) bool {
		return municipios[i].Nome < municipios[j].Nome
	})

	// Macrorregiões ordenadas por maior diferença (ou maior temperatura atual se sem histórico).
	macros := make([]HomeMacrorregiaoItem, 0, len(macroCur))
	for name, curVals := range macroCur {
		cAvg := meanSlice(curVals)
		var hAvg *float64
		if hasHistory && len(macroHist[name]) > 0 {
			hAvg = meanSlice(macroHist[name])
		}
		macros = append(macros, HomeMacrorregiaoItem{
			Macrorregiao: name,
			Atual:        cAvg,
			Tipica:       hAvg,
			Diferenca:    diffPtr(cAvg, hAvg),
		})
	}
	sort.Slice(macros, func(i, j int) bool {
		di, dj := 0.0, 0.0
		if macros[i].Diferenca != nil {
			di = *macros[i].Diferenca
		}
		if macros[j].Diferenca != nil {
			dj = *macros[j].Diferenca
		}
		if di != dj {
			return di > dj
		}
		return macros[i].Macrorregiao < macros[j].Macrorregiao
	})

	// Consulta 2: série dos últimos 30 dias fechados + faixa histórica dos anos comparados.
	offsetsForSerie := append([]int64{0}, validOffsets...)
	var serieBQ []homeSerieBQRow
	serieSQL := fmt.Sprintf(`
		WITH target_dates AS (
		  SELECT
		    DATE_SUB(@max_date, INTERVAL day_offset DAY) AS current_date,
		    year_offset,
		    DATE_SUB(DATE_SUB(@max_date, INTERVAL day_offset DAY), INTERVAL year_offset YEAR) AS target_date
		  FROM UNNEST(GENERATE_ARRAY(0, 29)) AS day_offset
		  CROSS JOIN UNNEST(@offsets) AS year_offset
		)
		SELECT
		  t.current_date,
		  t.year_offset,
		  AVG(f.temp_max_c) AS temp_max_avg
		FROM target_dates t
		JOIN %s f ON f.date = t.target_date
		WHERE f.date <= @max_date
		GROUP BY t.current_date, t.year_offset
		ORDER BY t.current_date, t.year_offset
	`, tbl)
	if err := s.bq.QueryInto(bq.WithQueryOp(ctx, "home_serie"), serieSQL, map[string]any{
		"max_date": anchorDate,
		"offsets":  offsetsForSerie,
	}, &serieBQ); err != nil {
		return nil, huma.Error500InternalServerError("erro consultando série de 30 dias da Home", err)
	}

	serieByDate := make(map[string]*HomeSerieItem)
	histSerieVals := make(map[string][]float64)
	for _, r := range serieBQ {
		if !r.CurrentDate.Valid || !r.TempMaxAvg.Valid {
			continue
		}
		ds := r.CurrentDate.Date.String()
		item := serieByDate[ds]
		if item == nil {
			item = &HomeSerieItem{Date: ds}
			serieByDate[ds] = item
		}
		v := round1(r.TempMaxAvg.Float64)
		if r.YearOffset == 0 {
			item.Atual = &v
		} else if hasHistory {
			histSerieVals[ds] = append(histSerieVals[ds], r.TempMaxAvg.Float64)
		}
	}

	serieDates := make([]string, 0, len(serieByDate))
	for ds := range serieByDate {
		serieDates = append(serieDates, ds)
	}
	sort.Strings(serieDates)

	serie := make([]HomeSerieItem, 0, len(serieDates))
	for _, ds := range serieDates {
		item := serieByDate[ds]
		if vals := histSerieVals[ds]; len(vals) > 0 {
			minV, maxV, sumV := vals[0], vals[0], 0.0
			for _, v := range vals {
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
				sumV += v
			}
			mn := round1(minV)
			mx := round1(maxV)
			md := round1(sumV / float64(len(vals)))
			item.HistMin = &mn
			item.HistMax = &mx
			item.HistMedia = &md
		}
		serie = append(serie, *item)
	}

	manchete := BuildHomeHeadline(HomeHeadlineInput{
		SemanaCompleta: semanaCompleta,
		AnosComparados: anosComparados,
		TempMaxAtual:   curMax,
		TempMaxTipico:  tipMax,
		TempMaxPorAno:  tempMaxPorAno,
		PrecipAtual:    curPrecip,
		PrecipTipico:   tipPrecip,
		PrecipPorAno:   precipPorAno,
	})
	subSerie, subMacro := BuildHomeSubtitles(serie, macros, anosComparados)

	inicio := anchorDate.AddDays(-(homeWindowDays - 1)).String()
	return &HomeResumoResponse{
		Periodo: &HomePeriodo{
			Inicio: inicio,
			Fim:    anchorDate.String(),
		},
		AnosComparados: anosComparados,
		SemanaCompleta: semanaCompleta,
		Manchete:       manchete,
		SubtituloSerie: subSerie,
		SubtituloMacro: subMacro,
		Estado:         estado,
		Picos:          picos,
		Municipios:     municipios,
		Macrorregioes:  macros,
		Serie:          serie,
	}, nil
}
