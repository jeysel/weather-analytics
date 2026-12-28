package handlers

import (
	"context"
	"fmt"
	"net/http"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel/weather-analytics/api/internal/bq"
	"github.com/jeysel/weather-analytics/api/internal/slug"
)

type ExtremoMunicipioRow struct {
	CityName         string   `json:"city_name"`
	Slug             string   `json:"slug"`
	Mesoregion       *string  `json:"mesoregion"`
	TempMax          *float64 `json:"temp_max"`
	TempMaxData      *string  `json:"temp_max_data"`
	TempMin          *float64 `json:"temp_min"`
	TempMinData      *string  `json:"temp_min_data"`
	PrecipMaxDia     *float64 `json:"precip_max_dia"`
	PrecipMaxDiaData *string  `json:"precip_max_dia_data"`
}

type ExtremosMunicipiosResponse struct {
	DataFechada *string               `json:"data_fechada"`
	Dias        int                   `json:"dias"`
	Rows        []ExtremoMunicipioRow `json:"rows"`
}

type RecordeItem struct {
	CityName   string   `json:"city_name"`
	Slug       string   `json:"slug"`
	Mesoregion *string  `json:"mesoregion,omitempty"`
	Valor      *float64 `json:"valor"`
	Data       *string  `json:"data"`
}

type CidadeExtremosJanela struct {
	DataInicial      *string  `json:"data_inicial"`
	DataFinal        *string  `json:"data_final"`
	DiasComDado      int64    `json:"dias_com_dado"`
	DiasNoPeriodo    int64    `json:"dias_no_periodo"`
	CoberturaPct     float64  `json:"cobertura_pct"`
	TempMax          *float64 `json:"temp_max"`
	TempMaxData      *string  `json:"temp_max_data"`
	TempMin          *float64 `json:"temp_min"`
	TempMinData      *string  `json:"temp_min_data"`
	PrecipMaxDia     *float64 `json:"precip_max_dia"`
	PrecipMaxDiaData *string  `json:"precip_max_dia_data"`
}

type ExtremosRecordesResponse struct {
	DataInicial     *string               `json:"data_inicial"`
	DataFinal       *string               `json:"data_final"`
	CoberturaPct    float64               `json:"cobertura_pct"`
	Calor           []RecordeItem         `json:"calor,omitempty"`
	Frio            []RecordeItem         `json:"frio,omitempty"`
	ChuvaDia        []RecordeItem         `json:"chuva_dia,omitempty"`
	CityName        string                `json:"city_name,omitempty"`
	Ultimos30Dias   *CidadeExtremosJanela `json:"ultimos_30_dias,omitempty"`
	Ultimos12Meses  *CidadeExtremosJanela `json:"ultimos_12_meses,omitempty"`
	TodoHistorico   *CidadeExtremosJanela `json:"todo_historico,omitempty"`
}

type extremosMunicipiosInput struct {
	Days int    `query:"days" default:"30" minimum:"7" maximum:"90"`
	Meso string `query:"meso"`
}

type extremosRecordesInput struct {
	City string `query:"city"`
}

type extremoMunBQRow struct {
	CityName         string               `bigquery:"city_name"`
	Mesoregion       bigquery.NullString  `bigquery:"mesoregion"`
	TempMax          bigquery.NullFloat64 `bigquery:"temp_max"`
	TempMaxData      bigquery.NullDate    `bigquery:"temp_max_data"`
	TempMin          bigquery.NullFloat64 `bigquery:"temp_min"`
	TempMinData      bigquery.NullDate    `bigquery:"temp_min_data"`
	PrecipMaxDia     bigquery.NullFloat64 `bigquery:"precip_max_dia"`
	PrecipMaxDiaData bigquery.NullDate    `bigquery:"precip_max_dia_data"`
}

type recordeEstadoBQRow struct {
	Categoria  string               `bigquery:"categoria"`
	CityName   string               `bigquery:"city_name"`
	Mesoregion bigquery.NullString  `bigquery:"mesoregion"`
	Valor      bigquery.NullFloat64 `bigquery:"valor"`
	Data       bigquery.NullDate    `bigquery:"data"`
}

type recordeMetaBQRow struct {
	FirstDate   bigquery.NullDate `bigquery:"first_date"`
	DaysWithRow int64             `bigquery:"days_with_row"`
}

type cidadeJanelaBQRow struct {
	Janela           string               `bigquery:"janela"`
	FirstDate        bigquery.NullDate    `bigquery:"first_date"`
	DiasComDado      int64                `bigquery:"dias_com_dado"`
	TempMax          bigquery.NullFloat64 `bigquery:"temp_max"`
	TempMaxData      bigquery.NullDate    `bigquery:"temp_max_data"`
	TempMin          bigquery.NullFloat64 `bigquery:"temp_min"`
	TempMinData      bigquery.NullDate    `bigquery:"temp_min_data"`
	PrecipMaxDia     bigquery.NullFloat64 `bigquery:"precip_max_dia"`
	PrecipMaxDiaData bigquery.NullDate    `bigquery:"precip_max_dia_data"`
}

func (s *Service) registerExtremos(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "extremos-municipios",
		Method:      http.MethodGet,
		Path:        "/api/v1/extremos/municipios",
		Summary:     "Extremos por município (calor, frio e maior chuva em um dia) com datas",
		Tags:        []string{"extremos"},
	}, func(ctx context.Context, in *extremosMunicipiosInput) (*struct{ Body ExtremosMunicipiosResponse }, error) {
		anchorStr, anchorDate, err := s.closedAnchorDate(ctx)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body ExtremosMunicipiosResponse }{
				Body: ExtremosMunicipiosResponse{Dias: in.Days, Rows: []ExtremoMunicipioRow{}},
			}, nil
		}
		clause, mesoParams, err := s.mesoFilter(ctx, in.Meso)
		if err != nil {
			return nil, err
		}
		cacheKey := fmt.Sprintf("%d|%s", in.Days, in.Meso)
		cacheGen, err := s.cacheAnchor(ctx, *anchorStr)
		if err != nil {
			return nil, err
		}
		resp, err := s.extremosMunCache.Do(ctx, cacheGen, cacheKey, func() (ExtremosMunicipiosResponse, error) {
			tbl, err := s.bq.Tbl(tableDaily, false)
			if err != nil {
				return ExtremosMunicipiosResponse{}, huma.Error500InternalServerError("erro montando tabela", err)
			}

			// Desempate pela data mais recente (ORDER BY valor DESC/ASC, date DESC); valores nulos ignorados.
			var rows []extremoMunBQRow
			if err := s.bq.QueryInto(bq.WithQueryOp(ctx, "extremos_municipios"), fmt.Sprintf(`
				SELECT
				  city_name,
				  ANY_VALUE(mesoregion) AS mesoregion,
				  ROUND(ARRAY_AGG(temp_max_c IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1)       AS temp_max,
				  ARRAY_AGG(IF(temp_max_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_max_data,
				  ROUND(ARRAY_AGG(temp_min_c IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1)        AS temp_min,
				  ARRAY_AGG(IF(temp_min_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)]  AS temp_min_data,
				  ROUND(ARRAY_AGG(precipitation_mm IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS precip_max_dia,
				  ARRAY_AGG(IF(precipitation_mm IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS precip_max_dia_data
				FROM %s
				WHERE %s
				  %s
				GROUP BY city_name
				ORDER BY city_name
			`, tbl, dateWindowClause("date", "days"), clause),
				mergeParams(map[string]any{"max_date": anchorDate, "days": int64(in.Days)}, mesoParams), &rows); err != nil {
				return ExtremosMunicipiosResponse{}, huma.Error500InternalServerError("erro consultando extremos por município", err)
			}

			out := make([]ExtremoMunicipioRow, 0, len(rows))
			for _, r := range rows {
				out = append(out, ExtremoMunicipioRow{
					CityName:         r.CityName,
					Slug:             slug.FromName(r.CityName),
					Mesoregion:       bq.NullStrPtr(r.Mesoregion),
					TempMax:          bq.NullFloatPtr(r.TempMax),
					TempMaxData:      bq.NullDatePtr(r.TempMaxData),
					TempMin:          bq.NullFloatPtr(r.TempMin),
					TempMinData:      bq.NullDatePtr(r.TempMinData),
					PrecipMaxDia:     bq.NullFloatPtr(r.PrecipMaxDia),
					PrecipMaxDiaData: bq.NullDatePtr(r.PrecipMaxDiaData),
				})
			}

			return ExtremosMunicipiosResponse{DataFechada: anchorStr, Dias: in.Days, Rows: out}, nil
		})
		if err != nil {
			return nil, err
		}
		return &struct{ Body ExtremosMunicipiosResponse }{Body: resp}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "extremos-recordes",
		Method:      http.MethodGet,
		Path:        "/api/v1/extremos/recordes",
		Summary:     "Recordes desde a primeira data disponível (top 5 do estado ou janelas de um município)",
		Tags:        []string{"extremos"},
	}, func(ctx context.Context, in *extremosRecordesInput) (*struct{ Body ExtremosRecordesResponse }, error) {
		if in.City != "" {
			if err := s.requireCidade(ctx, in.City); err != nil {
				return nil, err
			}
		}
		anchorStr, anchorDate, err := s.closedAnchorDate(ctx)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body ExtremosRecordesResponse }{Body: ExtremosRecordesResponse{}}, nil
		}

		cacheKey := "state"
		if in.City != "" {
			cacheKey = "city:" + in.City
		}
		cacheGen, err := s.cacheAnchor(ctx, *anchorStr)
		if err != nil {
			return nil, err
		}
		resp, err := s.extremosRecCache.Do(ctx, cacheGen, cacheKey, func() (ExtremosRecordesResponse, error) {
			tbl, err := s.bq.Tbl(tableDaily, false)
			if err != nil {
				return ExtremosRecordesResponse{}, huma.Error500InternalServerError("erro montando tabela", err)
			}

			var r ExtremosRecordesResponse
			if in.City == "" {
				r, err = s.queryStateRecordes(bq.WithQueryOp(ctx, "extremos_recordes_state"), tbl, anchorDate)
			} else {
				r, err = s.queryCityRecordes(bq.WithQueryOp(ctx, "extremos_recordes_city"), tbl, in.City, anchorDate)
			}
			if err != nil {
				return ExtremosRecordesResponse{}, huma.Error500InternalServerError("erro consultando recordes", err)
			}
			return r, nil
		})
		if err != nil {
			return nil, err
		}
		return &struct{ Body ExtremosRecordesResponse }{Body: resp}, nil
	})
}

func (s *Service) queryStateRecordes(ctx context.Context, tbl string, anchorDate civil.Date) (ExtremosRecordesResponse, error) {
	anchorStr := anchorDate.String()
	var metaRows []recordeMetaBQRow
	if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
		SELECT MIN(date) AS first_date, COUNT(DISTINCT date) AS days_with_row
		FROM %s
		WHERE date <= @max_date
	`, tbl), map[string]any{"max_date": anchorDate}, &metaRows); err != nil {
		return ExtremosRecordesResponse{}, err
	}

	var firstStr *string
	var covPct float64
	if len(metaRows) > 0 && metaRows[0].FirstDate.Valid {
		f := metaRows[0].FirstDate.Date
		fs := f.String()
		firstStr = &fs
		totalSpan := int64(anchorDate.DaysSince(f)) + 1
		if totalSpan > 0 {
			covPct = round1((float64(metaRows[0].DaysWithRow) / float64(totalSpan)) * 100)
		}
	}

	// Máximo 1 valor por município em cada categoria; empate resolvido pela data mais recente.
	var recRows []recordeEstadoBQRow
	if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
		WITH por_cidade AS (
		  SELECT
		    city_name,
		    ANY_VALUE(mesoregion) AS mesoregion,
		    ARRAY_AGG(STRUCT(ROUND(temp_max_c, 1) AS valor, date AS data) IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS max_t,
		    ARRAY_AGG(STRUCT(ROUND(temp_min_c, 1) AS valor, date AS data) IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)]  AS min_t,
		    ARRAY_AGG(STRUCT(ROUND(precipitation_mm, 1) AS valor, date AS data) IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS max_p
		  FROM %s
		  WHERE date <= @max_date
		  GROUP BY city_name
		)
		(SELECT 'calor' AS categoria, city_name, mesoregion, max_t.valor AS valor, max_t.data AS data
		 FROM por_cidade WHERE max_t.valor IS NOT NULL ORDER BY max_t.valor DESC, max_t.data DESC LIMIT 5)
		UNION ALL
		(SELECT 'frio' AS categoria, city_name, mesoregion, min_t.valor AS valor, min_t.data AS data
		 FROM por_cidade WHERE min_t.valor IS NOT NULL ORDER BY min_t.valor ASC, min_t.data DESC LIMIT 5)
		UNION ALL
		(SELECT 'chuva_dia' AS categoria, city_name, mesoregion, max_p.valor AS valor, max_p.data AS data
		 FROM por_cidade WHERE max_p.valor IS NOT NULL AND max_p.valor > 0 ORDER BY max_p.valor DESC, max_p.data DESC LIMIT 5)
	`, tbl), map[string]any{"max_date": anchorDate}, &recRows); err != nil {
		return ExtremosRecordesResponse{}, err
	}

	resp := ExtremosRecordesResponse{
		DataInicial:  firstStr,
		DataFinal:    &anchorStr,
		CoberturaPct: covPct,
		Calor:        []RecordeItem{},
		Frio:         []RecordeItem{},
		ChuvaDia:     []RecordeItem{},
	}
	for _, r := range recRows {
		item := RecordeItem{
			CityName:   r.CityName,
			Slug:       slug.FromName(r.CityName),
			Mesoregion: bq.NullStrPtr(r.Mesoregion),
			Valor:      bq.NullFloatPtr(r.Valor),
			Data:       bq.NullDatePtr(r.Data),
		}
		switch r.Categoria {
		case "calor":
			resp.Calor = append(resp.Calor, item)
		case "frio":
			resp.Frio = append(resp.Frio, item)
		case "chuva_dia":
			resp.ChuvaDia = append(resp.ChuvaDia, item)
		}
	}
	return resp, nil
}

func (s *Service) queryCityRecordes(ctx context.Context, tbl, city string, anchorDate civil.Date) (ExtremosRecordesResponse, error) {
	anchorStr := anchorDate.String()
	var rows []cidadeJanelaBQRow
	if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
		WITH base AS (
		  SELECT date, temp_max_c, temp_min_c, precipitation_mm
		  FROM %s
		  WHERE city_name = @city AND date <= @max_date
		)
		SELECT '30d' AS janela,
		       MIN(date) AS first_date,
		       COUNT(DISTINCT date) AS dias_com_dado,
		       ROUND(ARRAY_AGG(temp_max_c IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_max,
		       ARRAY_AGG(IF(temp_max_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_max_data,
		       ROUND(ARRAY_AGG(temp_min_c IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_min,
		       ARRAY_AGG(IF(temp_min_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_min_data,
		       ROUND(ARRAY_AGG(precipitation_mm IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS precip_max_dia,
		       ARRAY_AGG(IF(precipitation_mm IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS precip_max_dia_data
		FROM base WHERE date > DATE_SUB(@max_date, INTERVAL 30 DAY)
		UNION ALL
		SELECT '12m' AS janela,
		       MIN(date) AS first_date,
		       COUNT(DISTINCT date) AS dias_com_dado,
		       ROUND(ARRAY_AGG(temp_max_c IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_max,
		       ARRAY_AGG(IF(temp_max_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_max_data,
		       ROUND(ARRAY_AGG(temp_min_c IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_min,
		       ARRAY_AGG(IF(temp_min_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_min_data,
		       ROUND(ARRAY_AGG(precipitation_mm IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS precip_max_dia,
		       ARRAY_AGG(IF(precipitation_mm IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS precip_max_dia_data
		FROM base WHERE date > DATE_SUB(@max_date, INTERVAL 365 DAY)
		UNION ALL
		SELECT 'all' AS janela,
		       MIN(date) AS first_date,
		       COUNT(DISTINCT date) AS dias_com_dado,
		       ROUND(ARRAY_AGG(temp_max_c IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_max,
		       ARRAY_AGG(IF(temp_max_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_max_data,
		       ROUND(ARRAY_AGG(temp_min_c IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_min,
		       ARRAY_AGG(IF(temp_min_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_min_data,
		       ROUND(ARRAY_AGG(precipitation_mm IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS precip_max_dia,
		       ARRAY_AGG(IF(precipitation_mm IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS precip_max_dia_data
		FROM base
	`, tbl), map[string]any{"city": city, "max_date": anchorDate}, &rows); err != nil {
		return ExtremosRecordesResponse{}, err
	}

	buildJanela := func(r cidadeJanelaBQRow, expected int64) *CidadeExtremosJanela {
		var firstStr *string
		if r.FirstDate.Valid {
			s := r.FirstDate.Date.String()
			firstStr = &s
			if expected <= 0 {
				expected = int64(anchorDate.DaysSince(r.FirstDate.Date)) + 1
			}
		}
		var cov float64
		if expected > 0 {
			cov = round1((float64(r.DiasComDado) / float64(expected)) * 100)
			if cov > 100 {
				cov = 100
			}
		}
		return &CidadeExtremosJanela{
			DataInicial:      firstStr,
			DataFinal:        &anchorStr,
			DiasComDado:      r.DiasComDado,
			DiasNoPeriodo:    expected,
			CoberturaPct:     cov,
			TempMax:          bq.NullFloatPtr(r.TempMax),
			TempMaxData:      bq.NullDatePtr(r.TempMaxData),
			TempMin:          bq.NullFloatPtr(r.TempMin),
			TempMinData:      bq.NullDatePtr(r.TempMinData),
			PrecipMaxDia:     bq.NullFloatPtr(r.PrecipMaxDia),
			PrecipMaxDiaData: bq.NullDatePtr(r.PrecipMaxDiaData),
		}
	}

	resp := ExtremosRecordesResponse{
		CityName:  city,
		DataFinal: &anchorStr,
	}
	for _, r := range rows {
		switch r.Janela {
		case "30d":
			resp.Ultimos30Dias = buildJanela(r, 30)
		case "12m":
			resp.Ultimos12Meses = buildJanela(r, 365)
		case "all":
			j := buildJanela(r, 0)
			resp.TodoHistorico = j
			resp.DataInicial = j.DataInicial
			resp.CoberturaPct = j.CoberturaPct
		}
	}
	return resp, nil
}
