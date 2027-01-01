package handlers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel/weather-analytics/api/internal/bq"
)

type DateMetaResponse struct {
	MinDate *string `json:"min_date"`
	MaxDate *string `json:"max_date"`
}

type PipelineHealthResponse struct {
	LastDate            *string    `json:"last_date"`
	LastExtractedAt     *time.Time `json:"last_extracted_at"`
	CitiesOnLastDate    int64      `json:"cities_on_last_date"`
	TotalExpectedCities int        `json:"total_expected_cities"`
	TotalDailyRows      int64      `json:"total_daily_rows"`
	ExpectedDailyRows   int64      `json:"expected_daily_rows"`
	CoveragePct         float64    `json:"coverage_pct"`
	MissingDays         int64      `json:"missing_days"`
}

type mesoRow struct {
	Mesoregion string `bigquery:"mesoregion"`
}

type cityNameRow struct {
	CityName string `bigquery:"city_name"`
}

type pipelineHealthBQRow struct {
	FirstDate        bigquery.NullDate      `bigquery:"first_date"`
	LastExtractedAt  bigquery.NullTimestamp `bigquery:"last_extracted_at"`
	TotalDailyRows   bigquery.NullInt64     `bigquery:"total_daily_rows"`
	DistinctDays     bigquery.NullInt64     `bigquery:"distinct_days"`
	CitiesOnLastDate bigquery.NullInt64     `bigquery:"cities_on_last_date"`
}

func (s *Service) getMesorregioesList(ctx context.Context) ([]string, error) {
	s.refMu.RLock()
	if s.mesorregioes != nil {
		out := append([]string(nil), s.mesorregioes...)
		s.refMu.RUnlock()
		return out, nil
	}
	s.refMu.RUnlock()

	tbl, err := s.bq.Tbl(tableLocs, true)
	if err != nil {
		return nil, err
	}
	var rows []mesoRow
	sql := fmt.Sprintf(`
		SELECT DISTINCT mesoregion
		FROM %s
		WHERE mesoregion IS NOT NULL
		ORDER BY mesoregion
	`, tbl)
	if err := s.bq.QueryInto(ctx, sql, nil, &rows); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Mesoregion)
	}
	s.refMu.Lock()
	s.mesorregioes = out
	s.refMu.Unlock()
	return append([]string(nil), out...), nil
}

func (s *Service) getCidadesList(ctx context.Context) ([]string, error) {
	s.refMu.RLock()
	if s.cidades != nil {
		out := append([]string(nil), s.cidades...)
		s.refMu.RUnlock()
		return out, nil
	}
	s.refMu.RUnlock()

	tbl, err := s.bq.Tbl(tableLocs, true)
	if err != nil {
		return nil, err
	}
	var rows []cityNameRow
	sql := fmt.Sprintf(`
		SELECT city_name
		FROM %s
		ORDER BY city_name
	`, tbl)
	if err := s.bq.QueryInto(ctx, sql, nil, &rows); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.CityName)
	}
	s.refMu.Lock()
	s.cidades = out
	s.refMu.Unlock()
	return append([]string(nil), out...), nil
}

func (s *Service) registerRef(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "ref-mesorregioes",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/mesorregioes",
		Summary:     "Lista de mesorregiões",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []string }, error) {
		list, err := s.getMesorregioesList(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando mesorregiões", err)
		}
		return &struct{ Body []string }{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "ref-cidades",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/cidades",
		Summary:     "Lista de municípios",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []string }, error) {
		list, err := s.getCidadesList(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando cidades", err)
		}
		return &struct{ Body []string }{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "ref-daily-meta",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/daily-meta",
		Summary:     "Limites de data de mart_climate__daily_facts",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body DateMetaResponse }, error) {
		minD, err := s.bq.MinDate(ctx, tableDaily)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando min_date", err)
		}
		maxD, err := s.bq.MaxDate(ctx, tableDaily)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando max_date", err)
		}
		return &struct{ Body DateMetaResponse }{Body: DateMetaResponse{MinDate: minD, MaxDate: maxD}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "ref-alerts-meta",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/alerts-meta",
		Summary:     "Limites de data de mart_climate__alerts",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body DateMetaResponse }, error) {
		minD, err := s.bq.MinDate(ctx, tableAlerts)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro consultando min_date", err)
		}
		maxD, _, err := s.closedAnchorDate(ctx)
		if err != nil {
			return nil, err
		}
		return &struct{ Body DateMetaResponse }{Body: DateMetaResponse{MinDate: minD, MaxDate: maxD}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "ref-pipeline-health",
		Method:      http.MethodGet,
		Path:        "/api/v1/ref/pipeline-health",
		Summary:     "Observabilidade e frescor da camada marts",
		Tags:        []string{"ref"},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body PipelineHealthResponse }, error) {
		resp, err := s.getPipelineHealthCached(ctx)
		if err != nil {
			return nil, err
		}
		return &struct{ Body PipelineHealthResponse }{Body: resp}, nil
	})
}

func (s *Service) getPipelineHealthCached(ctx context.Context) (PipelineHealthResponse, error) {
	anchorStr, anchorDate, err := s.closedAnchorDate(ctx)
	if err != nil {
		return PipelineHealthResponse{}, err
	}
	if anchorStr == nil {
		cidades, err := s.getCidadesList(ctx)
		if err != nil {
			return PipelineHealthResponse{}, huma.Error500InternalServerError("erro consultando cidades", err)
		}
		return PipelineHealthResponse{TotalExpectedCities: len(cidades)}, nil
	}
	cacheKey, err := s.cacheAnchor(ctx, *anchorStr)
	if err != nil {
		return PipelineHealthResponse{}, err
	}
	return s.pipelineHealthCache.Do(ctx, cacheKey, "all", func() (PipelineHealthResponse, error) {
		return s.computePipelineHealth(ctx, anchorStr, anchorDate)
	})
}

func (s *Service) computePipelineHealth(ctx context.Context, anchorStr *string, anchorDate civil.Date) (PipelineHealthResponse, error) {
	cidades, err := s.getCidadesList(ctx)
	if err != nil {
		return PipelineHealthResponse{}, huma.Error500InternalServerError("erro consultando cidades", err)
	}
	tbl, err := s.bq.Tbl(tableDaily, false)
	if err != nil {
		return PipelineHealthResponse{}, huma.Error500InternalServerError("erro montando tabela", err)
	}
	var rows []pipelineHealthBQRow
	sql := fmt.Sprintf(`
		SELECT
		  MIN(date) AS first_date,
		  MAX(_extracted_at) AS last_extracted_at,
		  COUNT(*) AS total_daily_rows,
		  COUNT(DISTINCT date) AS distinct_days,
		  COUNT(DISTINCT IF(date = @max_date, location_id, NULL)) AS cities_on_last_date
		FROM %s
		WHERE date <= @max_date
	`, tbl)
	if err := s.bq.QueryInto(ctx, sql, map[string]any{"max_date": anchorDate}, &rows); err != nil {
		return PipelineHealthResponse{}, huma.Error500InternalServerError("erro consultando pipeline-health", err)
	}
	resp := PipelineHealthResponse{
		LastDate:            anchorStr,
		TotalExpectedCities: len(cidades),
	}
	if len(rows) > 0 {
		r := rows[0]
		resp.LastExtractedAt = bq.NullTimePtr(r.LastExtractedAt)
		if r.CitiesOnLastDate.Valid {
			resp.CitiesOnLastDate = r.CitiesOnLastDate.Int64
		}
		if r.TotalDailyRows.Valid {
			resp.TotalDailyRows = r.TotalDailyRows.Int64
		}
		if r.FirstDate.Valid && len(cidades) > 0 {
			spanDays := int64(anchorDate.DaysSince(r.FirstDate.Date)) + 1
			if spanDays > 0 {
				resp.ExpectedDailyRows = spanDays * int64(len(cidades))
				if resp.ExpectedDailyRows > 0 {
					pct := round1(float64(resp.TotalDailyRows) * 100.0 / float64(resp.ExpectedDailyRows))
					if pct > 100 {
						pct = 100
					}
					resp.CoveragePct = pct
				}
				distinctDays := int64(0)
				if r.DistinctDays.Valid {
					distinctDays = r.DistinctDays.Int64
				}
				if spanDays > distinctDays {
					resp.MissingDays = spanDays - distinctDays
				}
			}
		}
	}
	return resp, nil
}
