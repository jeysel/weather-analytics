package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel/weather-analytics/api/internal/bq"
)

type MacrorregiaoRow struct {
	Mesoregion           string   `json:"mesoregion"`
	Municipios           int64    `json:"municipios"`
	TempMaxMedia         *float64 `json:"temp_max_media"`
	TempMinMedia         *float64 `json:"temp_min_media"`
	PrecipMedia          *float64 `json:"precip_media"`
	PrecipAcumulada      *float64 `json:"precip_acumulada"`
	PrecipAcumuladaMedia *float64 `json:"precip_acumulada_media"`
	Alertas              int64    `json:"alertas"`
}

type RelatorioMacrorregiaoResponse struct {
	Rows       []MacrorregiaoRow `json:"rows"`
	TotalGeral *MacrorregiaoRow  `json:"total_geral"`
}

type relatorioMacroInput struct {
	Dias int `query:"dias" default:"30" minimum:"7" maximum:"365"`
}

type macroClimaBQRow struct {
	Mesoregion           string               `bigquery:"mesoregion"`
	Municipios           int64                `bigquery:"municipios"`
	TempMaxMedia         bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMinMedia         bigquery.NullFloat64 `bigquery:"temp_min_media"`
	PrecipMedia          bigquery.NullFloat64 `bigquery:"precip_media"`
	PrecipAcumulada      bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	PrecipAcumuladaMedia bigquery.NullFloat64 `bigquery:"precip_acumulada_media"`
}

type macroTotalBQRow struct {
	Municipios           int64                `bigquery:"municipios"`
	TempMaxMedia         bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMinMedia         bigquery.NullFloat64 `bigquery:"temp_min_media"`
	PrecipMedia          bigquery.NullFloat64 `bigquery:"precip_media"`
	PrecipAcumulada      bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	PrecipAcumuladaMedia bigquery.NullFloat64 `bigquery:"precip_acumulada_media"`
}

type macroAlertaBQRow struct {
	Mesoregion string `bigquery:"mesoregion"`
	Alertas    int64  `bigquery:"alertas"`
}

func (s *Service) registerRelatorioMacrorregiao(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "relatorio-macrorregiao-dados",
		Method:      http.MethodGet,
		Path:        "/api/v1/relatorio-macrorregiao/dados",
		Summary:     "Panorama agregado das 8 macrorregiões com total geral",
		Tags:        []string{"relatorio-macrorregiao"},
	}, func(ctx context.Context, in *relatorioMacroInput) (*struct{ Body RelatorioMacrorregiaoResponse }, error) {
		anchorStr, anchorDate, err := s.closedAnchorDate(ctx)
		if err != nil {
			return nil, err
		}
		if anchorStr == nil {
			return &struct{ Body RelatorioMacrorregiaoResponse }{
				Body: RelatorioMacrorregiaoResponse{Rows: []MacrorregiaoRow{}},
			}, nil
		}

		cacheGen, err := s.cacheAnchor(ctx, *anchorStr)
		if err != nil {
			return nil, err
		}
		resp, err := s.relMacroCache.Do(ctx, cacheGen, strconv.Itoa(in.Dias), func() (RelatorioMacrorregiaoResponse, error) {
			return s.computeRelatorioMacrorregiao(ctx, anchorDate, in.Dias)
		})
		if err != nil {
			return nil, err
		}
		return &struct{ Body RelatorioMacrorregiaoResponse }{Body: resp}, nil
	})
}

func (s *Service) computeRelatorioMacrorregiao(ctx context.Context, anchorDate civil.Date, dias int) (RelatorioMacrorregiaoResponse, error) {
	dailyTbl, err := s.bq.Tbl(tableDaily, false)
	if err != nil {
		return RelatorioMacrorregiaoResponse{}, huma.Error500InternalServerError("erro montando tabela", err)
	}

	var climaBQ []macroClimaBQRow
	if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
		SELECT
		  mesoregion,
		  COUNT(DISTINCT city_name)                                       AS municipios,
		  ROUND(AVG(temp_max_c), 1)                                       AS temp_max_media,
		  ROUND(AVG(temp_min_c), 1)                                       AS temp_min_media,
		  ROUND(AVG(precipitation_mm), 2)                                 AS precip_media,
		  ROUND(SUM(precipitation_mm), 1)                                 AS precip_acumulada,
		  ROUND(SUM(precipitation_mm) / NULLIF(COUNT(DISTINCT city_name), 0), 1) AS precip_acumulada_media
		FROM %s
		WHERE %s
		  AND mesoregion IS NOT NULL
		GROUP BY mesoregion
		ORDER BY mesoregion
	`, dailyTbl, dateWindowClause("date", "dias")), map[string]any{"max_date": anchorDate, "dias": int64(dias)}, &climaBQ); err != nil {
		return RelatorioMacrorregiaoResponse{}, huma.Error500InternalServerError("erro consultando relatório macrorregião", err)
	}

	alertasPorMeso := make(map[string]int64)
	var totalAlertas int64
	alertsTbl, err := s.bq.Tbl(tableAlerts, false)
	if err != nil {
		return RelatorioMacrorregiaoResponse{}, huma.Error500InternalServerError("erro montando tabela", err)
	}
	var alertRows []macroAlertaBQRow
	if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
		SELECT mesoregion, COUNT(*) AS alertas
		FROM %s
		WHERE %s
		  AND mesoregion IS NOT NULL
		GROUP BY mesoregion
	`, alertsTbl, dateWindowClause("date", "dias")), map[string]any{"max_date": anchorDate, "dias": int64(dias)}, &alertRows); err != nil {
		return RelatorioMacrorregiaoResponse{}, huma.Error500InternalServerError("erro consultando alertas por macrorregião", err)
	}
	for _, r := range alertRows {
		alertasPorMeso[r.Mesoregion] = r.Alertas
		totalAlertas += r.Alertas
	}

	rows := make([]MacrorregiaoRow, 0, len(climaBQ))
	for _, r := range climaBQ {
		rows = append(rows, MacrorregiaoRow{
			Mesoregion:           r.Mesoregion,
			Municipios:           r.Municipios,
			TempMaxMedia:         bq.NullFloatPtr(r.TempMaxMedia),
			TempMinMedia:         bq.NullFloatPtr(r.TempMinMedia),
			PrecipMedia:          bq.NullFloatPtr(r.PrecipMedia),
			PrecipAcumulada:      bq.NullFloatPtr(r.PrecipAcumulada),
			PrecipAcumuladaMedia: bq.NullFloatPtr(r.PrecipAcumuladaMedia),
			Alertas:              alertasPorMeso[r.Mesoregion],
		})
	}

	var totalBQ []macroTotalBQRow
	if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
		SELECT
		  COUNT(DISTINCT city_name)                                       AS municipios,
		  ROUND(AVG(temp_max_c), 1)                                       AS temp_max_media,
		  ROUND(AVG(temp_min_c), 1)                                       AS temp_min_media,
		  ROUND(AVG(precipitation_mm), 2)                                 AS precip_media,
		  ROUND(SUM(precipitation_mm), 1)                                 AS precip_acumulada,
		  ROUND(SUM(precipitation_mm) / NULLIF(COUNT(DISTINCT city_name), 0), 1) AS precip_acumulada_media
		FROM %s
		WHERE %s
	`, dailyTbl, dateWindowClause("date", "dias")), map[string]any{"max_date": anchorDate, "dias": int64(dias)}, &totalBQ); err != nil {
		return RelatorioMacrorregiaoResponse{}, huma.Error500InternalServerError("erro consultando total geral macrorregião", err)
	}

	var totalGeral *MacrorregiaoRow
	if len(totalBQ) > 0 && totalBQ[0].TempMaxMedia.Valid {
		t := totalBQ[0]
		totalGeral = &MacrorregiaoRow{
			Mesoregion:           "Total Geral",
			Municipios:           t.Municipios,
			TempMaxMedia:         bq.NullFloatPtr(t.TempMaxMedia),
			TempMinMedia:         bq.NullFloatPtr(t.TempMinMedia),
			PrecipMedia:          bq.NullFloatPtr(t.PrecipMedia),
			PrecipAcumulada:      bq.NullFloatPtr(t.PrecipAcumulada),
			PrecipAcumuladaMedia: bq.NullFloatPtr(t.PrecipAcumuladaMedia),
			Alertas:              totalAlertas,
		}
	}

	return RelatorioMacrorregiaoResponse{Rows: rows, TotalGeral: totalGeral}, nil
}
