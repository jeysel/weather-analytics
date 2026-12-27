package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"github.com/danielgtaylor/huma/v2"

	"github.com/jeysel/weather-analytics/api/internal/bq"
)

type MesRow struct {
	YearMonth        string   `json:"year_month"`
	CityName         string   `json:"city_name"`
	TempMaxMedia     *float64 `json:"temp_max_media"`
	TempMinMedia     *float64 `json:"temp_min_media"`
	AmplitudeMedia   *float64 `json:"amplitude_media"`
	PrecipAcumulada  *float64 `json:"precip_acumulada"`
	DiasChuva        int64    `json:"dias_chuva"`
	VentoMaximo      *float64 `json:"vento_maximo"`
	DiasComDado      int64    `json:"dias_com_dado"`
	DiasNoPeriodo    int64    `json:"dias_no_periodo"`
	TempMaxAbs       *float64 `json:"temp_max_abs,omitempty"`
	TempMaxAbsDate   *string  `json:"temp_max_abs_date,omitempty"`
	TempMinAbs       *float64 `json:"temp_min_abs,omitempty"`
	TempMinAbsDate   *string  `json:"temp_min_abs_date,omitempty"`
	PrecipMaxDia     *float64 `json:"precip_max_dia,omitempty"`
	PrecipMaxDiaDate *string  `json:"precip_max_dia_date,omitempty"`
}

type MensalAgg struct {
	CityName        string   `json:"city_name"`
	TempMaxMedia    *float64 `json:"temp_max_media"`
	TempMinMedia    *float64 `json:"temp_min_media"`
	AmplitudeMedia  *float64 `json:"amplitude_media"`
	PrecipAcumulada *float64 `json:"precip_acumulada"`
	DiasChuva       int64    `json:"dias_chuva"`
	VentoMaximo     *float64 `json:"vento_maximo"`
}

type RelatorioMensalResponse struct {
	Meses           []MesRow    `json:"meses"`
	Subtotais       []MensalAgg `json:"subtotais"`
	TotalGeral      *MensalAgg  `json:"total_geral"`
	FimEfetivo      *string     `json:"fim_efetivo,omitempty"`
	PeriodoLimitado bool        `json:"periodo_limitado,omitempty"`
}

type relatorioMensalInput struct {
	Cidades []string `query:"cidades" required:"true"`
	Inicio  string   `query:"inicio" required:"true"`
	Fim     string   `query:"fim" required:"true"`
}

func (in *relatorioMensalInput) Resolve(ctx huma.Context) []error {
	if repeated := extractRepeatedQuery(ctx.URL(), "cidades"); len(repeated) > 0 {
		in.Cidades = repeated
	}
	return nil
}

type mesBQRow struct {
	YearMonth        string               `bigquery:"year_month"`
	CityName         string               `bigquery:"city_name"`
	TempMaxMedia     bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMinMedia     bigquery.NullFloat64 `bigquery:"temp_min_media"`
	AmplitudeMedia   bigquery.NullFloat64 `bigquery:"amplitude_media"`
	PrecipAcumulada  bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	DiasChuva        int64                `bigquery:"dias_chuva"`
	VentoMaximo      bigquery.NullFloat64 `bigquery:"vento_maximo"`
	DiasComDado      int64                `bigquery:"dias_com_dado"`
	TempMaxAbs       bigquery.NullFloat64 `bigquery:"temp_max_abs"`
	TempMaxAbsDate   bigquery.NullDate    `bigquery:"temp_max_abs_date"`
	TempMinAbs       bigquery.NullFloat64 `bigquery:"temp_min_abs"`
	TempMinAbsDate   bigquery.NullDate    `bigquery:"temp_min_abs_date"`
	PrecipMaxDia     bigquery.NullFloat64 `bigquery:"precip_max_dia"`
	PrecipMaxDiaDate bigquery.NullDate    `bigquery:"precip_max_dia_date"`
}

type mensalSubBQRow struct {
	CityName        string               `bigquery:"city_name"`
	TempMaxMedia    bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMinMedia    bigquery.NullFloat64 `bigquery:"temp_min_media"`
	AmplitudeMedia  bigquery.NullFloat64 `bigquery:"amplitude_media"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	DiasChuva       int64                `bigquery:"dias_chuva"`
	VentoMaximo     bigquery.NullFloat64 `bigquery:"vento_maximo"`
}

type mensalTotalBQRow struct {
	TempMaxMedia    bigquery.NullFloat64 `bigquery:"temp_max_media"`
	TempMinMedia    bigquery.NullFloat64 `bigquery:"temp_min_media"`
	AmplitudeMedia  bigquery.NullFloat64 `bigquery:"amplitude_media"`
	PrecipAcumulada bigquery.NullFloat64 `bigquery:"precip_acumulada"`
	DiasChuva       int64                `bigquery:"dias_chuva"`
	VentoMaximo     bigquery.NullFloat64 `bigquery:"vento_maximo"`
}

// parseYearMonth valida estritamente YYYY-MM (ano 0001..9999, mês 01..12) e
// devolve o 1º dia do mês (para filtro na coluna de partição `date` — spec 033).
func parseYearMonth(s string) (civil.Date, error) {
	if len(s) != 7 || s[4] != '-' {
		return civil.Date{}, fmt.Errorf("formato inválido: %q", s)
	}
	year, err := strconv.Atoi(s[:4])
	if err != nil || year < 1 || year > 9999 {
		return civil.Date{}, fmt.Errorf("ano inválido: %q", s)
	}
	month, err := strconv.Atoi(s[5:])
	if err != nil || month < 1 || month > 12 {
		return civil.Date{}, fmt.Errorf("mês inválido: %q", s)
	}
	return civil.Date{Year: year, Month: time.Month(month), Day: 1}, nil
}

// nextMonthFirstDay devolve o 1º dia do mês seguinte para limite superior exclusivo (`date < @fim_date_excl`).
func nextMonthFirstDay(d civil.Date) (civil.Date, error) {
	if d.Month == time.December {
		if d.Year >= 9999 {
			return civil.Date{}, fmt.Errorf("mês final fora do intervalo representável: %s", d.String())
		}
		return civil.Date{Year: d.Year + 1, Month: time.January, Day: 1}, nil
	}
	return civil.Date{Year: d.Year, Month: d.Month + 1, Day: 1}, nil
}

// daysInMonthForPeriod calcula quantos dias pertencem ao mês no período fechado:
// para o mês corrente (onde cai closedDate), conta apenas até o dia fechado (spec 040).
func daysInMonthForPeriod(ym string, closedDate *civil.Date) int64 {
	first, err := parseYearMonth(ym)
	if err != nil {
		return 0
	}
	next, err := nextMonthFirstDay(first)
	if err != nil {
		return 0
	}
	daysInMonth := int64(next.DaysSince(first))
	if closedDate == nil {
		return daysInMonth
	}
	if first.Year == closedDate.Year && first.Month == closedDate.Month {
		return int64(closedDate.Day)
	}
	if first.After(*closedDate) {
		return 0
	}
	return daysInMonth
}

const relMensalAggSQL = `
	ROUND(AVG(temp_max_c), 1)                        AS temp_max_media,
	ROUND(AVG(temp_min_c), 1)                        AS temp_min_media,
	ROUND(AVG(temp_amplitude_c), 1)                  AS amplitude_media,
	ROUND(SUM(precipitation_mm), 1)                  AS precip_acumulada,
	COUNTIF(precipitation_mm >= @rain_threshold)     AS dias_chuva,
	ROUND(MAX(wind_speed_max_kmh), 1)                AS vento_maximo
`

func (s *Service) registerRelatorioMensal(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "relatorio-mensal-dados",
		Method:      http.MethodGet,
		Path:        "/api/v1/relatorio-mensal/dados",
		Summary:     "Consolidado mensal por cidade com subtotais e total geral",
		Tags:        []string{"relatorio-mensal"},
	}, func(ctx context.Context, in *relatorioMensalInput) (*struct{ Body RelatorioMensalResponse }, error) {
		if len(in.Cidades) == 0 {
			return nil, huma.Error422UnprocessableEntity("Informe ao menos uma cidade.")
		}
		inicioDate, err := parseYearMonth(in.Inicio)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("`inicio`/`fim` devem ser YYYY-MM válidos.")
		}
		fimMonthStart, err := parseYearMonth(in.Fim)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("`inicio`/`fim` devem ser YYYY-MM válidos.")
		}
		fimDateExcl, err := nextMonthFirstDay(fimMonthStart)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity("`fim` fora do intervalo representável.")
		}
		if inicioDate.After(fimMonthStart) {
			return nil, huma.Error422UnprocessableEntity("`inicio` posterior a `fim`.")
		}
		for _, city := range in.Cidades {
			if err := s.requireCidade(ctx, city); err != nil {
				return nil, err
			}
		}

		closedStr, closedDateVal, err := s.closedAnchorDate(ctx)
		if err != nil {
			return nil, err
		}
		var closedPtr *civil.Date
		effectiveExcl := fimDateExcl
		periodoLimitado := false
		fimEfetivoStr := fimDateExcl.AddDays(-1).String()
		if closedStr != nil {
			closedPtr = &closedDateVal
			closedExcl := closedDateVal.AddDays(1)
			if fimDateExcl.After(closedExcl) {
				effectiveExcl = closedExcl
				periodoLimitado = true
				fimEfetivoStr = closedDateVal.String()
			}
		}
		if !inicioDate.Before(effectiveExcl) {
			return &struct{ Body RelatorioMensalResponse }{
				Body: RelatorioMensalResponse{
					Meses:           []MesRow{},
					Subtotais:       []MensalAgg{},
					FimEfetivo:      &fimEfetivoStr,
					PeriodoLimitado: periodoLimitado,
				},
			}, nil
		}

		// Garante teto de 10.000 linhas retornadas pelo BigQuery (spec 044, REQ-15).
		lastEffMonth := effectiveExcl.AddDays(-1)
		totalMonths := (lastEffMonth.Year-inicioDate.Year)*12 + int(lastEffMonth.Month-inicioDate.Month) + 1
		if totalMonths > 0 && len(in.Cidades)*totalMonths > maxServingQueryRows {
			return nil, huma.Error422UnprocessableEntity(
				fmt.Sprintf("Consulta excede o limite de %d linhas (%d cidades × %d meses). Reduza o período ou o número de municípios.",
					maxServingQueryRows, len(in.Cidades), totalMonths),
			)
		}

		placeholders := make([]string, len(in.Cidades))
		params := map[string]any{
			"inicio":         in.Inicio,
			"fim":            in.Fim,
			"inicio_date":    inicioDate,
			"fim_date_excl":  effectiveExcl,
			"rain_threshold": rainDayThresholdMM,
		}
		for i, c := range in.Cidades {
			key := fmt.Sprintf("c%d", i)
			placeholders[i] = "@" + key
			params[key] = c
		}
		// Filtro em `date` poda partições mensais no BigQuery (spec 033) e limita ao dia fechado (spec 039);
		// `year_month` é mantido por redundância e aproveitamento do cluster.
		where := fmt.Sprintf(
			"WHERE city_name IN (%s)\n  AND date >= @inicio_date\n  AND date < @fim_date_excl\n  AND year_month BETWEEN @inicio AND @fim",
			strings.Join(placeholders, ", "),
		)

		tbl, err := s.bq.Tbl(tableDaily, false)
		if err != nil {
			return nil, huma.Error500InternalServerError("erro montando tabela", err)
		}

		var mesesBQ []mesBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT year_month, city_name, COUNT(DISTINCT date) AS dias_com_dado, %s,
			       ROUND(ARRAY_AGG(temp_max_c IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_max_abs,
			       ARRAY_AGG(IF(temp_max_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_max_c DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_max_abs_date,
			       ROUND(ARRAY_AGG(temp_min_c IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS temp_min_abs,
			       ARRAY_AGG(IF(temp_min_c IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY temp_min_c ASC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS temp_min_abs_date,
			       ROUND(ARRAY_AGG(precipitation_mm IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)], 1) AS precip_max_dia,
			       ARRAY_AGG(IF(precipitation_mm IS NOT NULL, date, NULL) IGNORE NULLS ORDER BY precipitation_mm DESC, date DESC LIMIT 1)[SAFE_OFFSET(0)] AS precip_max_dia_date
			FROM %s
			%s
			GROUP BY year_month, city_name
			ORDER BY city_name, year_month
		`, relMensalAggSQL, tbl, where), params, &mesesBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando consolidado mensal", err)
		}

		var subsBQ []mensalSubBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT city_name, %s
			FROM %s
			%s
			GROUP BY city_name
			ORDER BY city_name
		`, relMensalAggSQL, tbl, where), params, &subsBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando subtotais mensais", err)
		}

		var totalBQ []mensalTotalBQRow
		if err := s.bq.QueryInto(ctx, fmt.Sprintf(`
			SELECT %s
			FROM %s
			%s
		`, relMensalAggSQL, tbl, where), params, &totalBQ); err != nil {
			return nil, huma.Error500InternalServerError("erro consultando total geral mensal", err)
		}

		meses := make([]MesRow, 0, len(mesesBQ))
		for _, r := range mesesBQ {
			meses = append(meses, MesRow{
				YearMonth:        r.YearMonth,
				CityName:         r.CityName,
				TempMaxMedia:     bq.NullFloatPtr(r.TempMaxMedia),
				TempMinMedia:     bq.NullFloatPtr(r.TempMinMedia),
				AmplitudeMedia:   bq.NullFloatPtr(r.AmplitudeMedia),
				PrecipAcumulada:  bq.NullFloatPtr(r.PrecipAcumulada),
				DiasChuva:        r.DiasChuva,
				VentoMaximo:      bq.NullFloatPtr(r.VentoMaximo),
				DiasComDado:      r.DiasComDado,
				DiasNoPeriodo:    daysInMonthForPeriod(r.YearMonth, closedPtr),
				TempMaxAbs:       bq.NullFloatPtr(r.TempMaxAbs),
				TempMaxAbsDate:   bq.NullDatePtr(r.TempMaxAbsDate),
				TempMinAbs:       bq.NullFloatPtr(r.TempMinAbs),
				TempMinAbsDate:   bq.NullDatePtr(r.TempMinAbsDate),
				PrecipMaxDia:     bq.NullFloatPtr(r.PrecipMaxDia),
				PrecipMaxDiaDate: bq.NullDatePtr(r.PrecipMaxDiaDate),
			})
		}

		subs := make([]MensalAgg, 0, len(subsBQ))
		for _, r := range subsBQ {
			subs = append(subs, MensalAgg{
				CityName:        r.CityName,
				TempMaxMedia:    bq.NullFloatPtr(r.TempMaxMedia),
				TempMinMedia:    bq.NullFloatPtr(r.TempMinMedia),
				AmplitudeMedia:  bq.NullFloatPtr(r.AmplitudeMedia),
				PrecipAcumulada: bq.NullFloatPtr(r.PrecipAcumulada),
				DiasChuva:       r.DiasChuva,
				VentoMaximo:     bq.NullFloatPtr(r.VentoMaximo),
			})
		}

		var totalGeral *MensalAgg
		if len(totalBQ) > 0 && totalBQ[0].TempMaxMedia.Valid {
			t := totalBQ[0]
			totalGeral = &MensalAgg{
				CityName:        "Total Geral",
				TempMaxMedia:    bq.NullFloatPtr(t.TempMaxMedia),
				TempMinMedia:    bq.NullFloatPtr(t.TempMinMedia),
				AmplitudeMedia:  bq.NullFloatPtr(t.AmplitudeMedia),
				PrecipAcumulada: bq.NullFloatPtr(t.PrecipAcumulada),
				DiasChuva:       t.DiasChuva,
				VentoMaximo:     bq.NullFloatPtr(t.VentoMaximo),
			}
		}

		return &struct{ Body RelatorioMensalResponse }{
			Body: RelatorioMensalResponse{
				Meses:           meses,
				Subtotais:       subs,
				TotalGeral:      totalGeral,
				FimEfetivo:      &fimEfetivoStr,
				PeriodoLimitado: periodoLimitado,
			},
		}, nil
	})
}
