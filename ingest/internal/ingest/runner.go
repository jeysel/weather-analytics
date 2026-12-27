package ingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// StoreFactory cria o Store somente após a coleta ser validada abaixo do limite de falhas.
type StoreFactory func(ctx context.Context, cfg Config) (Store, error)

// DateChunk representa um subperíodo contíguo [Start, End] (inclusive) em YYYY-MM-DD.
type DateChunk struct {
	Start string
	End   string
}

// RunOptions configura opções de recarga seletiva sem alterar o modo diário padrão.
type RunOptions struct {
	LocationIDs  []string
	DryRun       bool
	SkipExisting bool
	DailyOnly    bool
	ChunkDays    int
	ChunkPause   time.Duration
	Now          time.Time
}

// Summary resume o resultado de uma execução de ingestão.
type Summary struct {
	DailyCount     int
	HourlyCount    int
	FailedCount    int
	TotalCount     int
	FailureRate    float64
	Chunks         int
	Batches        int
	EstimatedCalls int
	DryRun         bool
}

// ValidateDateRange valida -start e -end em recarga: exige ambos juntos, formato YYYY-MM-DD,
// start <= end e recusa datas futuras em relação a hoje (America/Sao_Paulo).
func ValidateDateRange(startStr, endStr string, now time.Time) (time.Time, time.Time, error) {
	if (startStr == "") != (endStr == "") {
		return time.Time{}, time.Time{}, errors.New("-start e -end devem ser informados juntos")
	}
	if startStr == "" && endStr == "" {
		return time.Time{}, time.Time{}, errors.New("período vazio")
	}
	start, err := time.Parse("2006-01-02", startStr)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("-start inválido (%q): use YYYY-MM-DD", startStr)
	}
	end, err := time.Parse("2006-01-02", endStr)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("-end inválido (%q): use YYYY-MM-DD", endStr)
	}
	if end.Before(start) {
		return time.Time{}, time.Time{}, fmt.Errorf("-end (%s) anterior a -start (%s)", endStr, startStr)
	}

	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("BRT", -3*3600)
	}
	todayStr := now.In(loc).Format("2006-01-02")
	today, _ := time.Parse("2006-01-02", todayStr)
	if end.After(today) {
		return time.Time{}, time.Time{}, fmt.Errorf("-end (%s) não pode ser data futura (hoje: %s)", endStr, todayStr)
	}
	return start, end, nil
}

// ValidateHourlyRetention recusa gravação em weather_raw.open_meteo_hourly quando
// startDate é anterior ao limite seguro de retenção (445 dias antes de hoje, com
// margem de 5 dias sobre a expiração de partição de 450 dias do BigQuery).
func ValidateHourlyRetention(startDate string, now time.Time) error {
	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return fmt.Errorf("data inicial inválida (%q): %w", startDate, err)
	}
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("BRT", -3*3600)
	}
	todayStr := now.In(loc).Format("2006-01-02")
	today, _ := time.Parse("2006-01-02", todayStr)
	cutoff := today.AddDate(0, 0, -HourlyRetentionSafeDays)
	if start.Before(cutoff) {
		return fmt.Errorf(
			"start (%s) é anterior ao limite seguro de retenção de open_meteo_hourly (%s, %d dias antes de %s; partições expiram em 450 dias): use -daily-only",
			startDate,
			cutoff.Format("2006-01-02"),
			HourlyRetentionSafeDays,
			todayStr,
		)
	}
	return nil
}

// SplitDateChunks divide [startDate, endDate] em blocos contíguos de até chunkDays dias.
// Quando chunkDays <= 0, retorna um único bloco com o intervalo completo.
func SplitDateChunks(startDate, endDate string, chunkDays int) ([]DateChunk, error) {
	start, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		return nil, fmt.Errorf("data inicial inválida (%q): %w", startDate, err)
	}
	end, err := time.Parse("2006-01-02", endDate)
	if err != nil {
		return nil, fmt.Errorf("data final inválida (%q): %w", endDate, err)
	}
	if end.Before(start) {
		return nil, fmt.Errorf("data final (%s) anterior à inicial (%s)", endDate, startDate)
	}
	if chunkDays <= 0 {
		return []DateChunk{{Start: startDate, End: endDate}}, nil
	}

	var chunks []DateChunk
	for cur := start; !cur.After(end); {
		chunkEnd := cur.AddDate(0, 0, chunkDays-1)
		if chunkEnd.After(end) {
			chunkEnd = end
		}
		chunks = append(chunks, DateChunk{
			Start: cur.Format("2006-01-02"),
			End:   chunkEnd.Format("2006-01-02"),
		})
		cur = chunkEnd.AddDate(0, 0, 1)
	}
	return chunks, nil
}

// Run preserva a assinatura histórica para o modo diário padrão.
func Run(
	ctx context.Context,
	cfg Config,
	startDate, endDate string,
	locations []Location,
	fetcher Fetcher,
	storeFactory StoreFactory,
) (Summary, error) {
	return RunWithOptions(ctx, cfg, startDate, endDate, locations, fetcher, storeFactory, RunOptions{})
}

// RunWithOptions executa a coleta concorrente na Open-Meteo (com divisão opcional em blocos),
// valida a taxa de falhas e grava no BigQuery conforme RunOptions.
func RunWithOptions(
	ctx context.Context,
	cfg Config,
	startDate, endDate string,
	locations []Location,
	fetcher Fetcher,
	storeFactory StoreFactory,
	opts RunOptions,
) (Summary, error) {
	if len(locations) == 0 {
		return Summary{}, errors.New("nenhum município carregado para ingestão")
	}
	chunks, err := SplitDateChunks(startDate, endDate, opts.ChunkDays)
	if err != nil {
		return Summary{}, err
	}

	// Proteção contra expiração de 450 dias em weather_raw.open_meteo_hourly:
	// nunca gravar horas que expirariam antes de o dbt conseguir lê-las.
	if !opts.DailyOnly {
		now := opts.Now
		if now.IsZero() {
			now = time.Now()
		}
		if err := ValidateHourlyRetention(startDate, now); err != nil {
			return Summary{}, err
		}
	}

	batches := ChunkLocations(locations, cfg.BatchSize)
	estimatedCalls := len(chunks) * len(batches)

	if opts.DryRun {
		slog.Info(
			"Simulação (-dry-run): nenhuma escrita será realizada",
			"start", startDate,
			"end", endDate,
			"locations", len(locations),
			"locations_filter", len(opts.LocationIDs),
			"chunks", len(chunks),
			"batches_per_chunk", len(batches),
			"estimated_http_calls", estimatedCalls,
			"skip_existing", opts.SkipExisting,
			"daily_only", opts.DailyOnly,
			"api_base", cfg.APIBase,
		)
		return Summary{
			TotalCount:     len(locations),
			Chunks:         len(chunks),
			Batches:        len(batches),
			EstimatedCalls: estimatedCalls,
			DryRun:         true,
		}, nil
	}

	if cfg.GCPProject == "" {
		return Summary{}, errors.New("GCP_PROJECT_ID não definido")
	}

	concurrency := cfg.Concurrency
	if concurrency < 1 {
		concurrency = 1
	}

	var totalSummary Summary
	totalSummary.TotalCount = len(locations)
	totalSummary.Chunks = len(chunks)
	totalSummary.Batches = len(batches)
	totalSummary.EstimatedCalls = estimatedCalls

	var store Store
	defer func() {
		if store != nil {
			_ = store.Close()
		}
	}()

	for chunkIdx, chunk := range chunks {
		extractedAt := time.Now().UTC().Format(time.RFC3339)

		slog.Info(
			"Iniciando coleta Open-Meteo",
			"chunk", fmt.Sprintf("%d/%d", chunkIdx+1, len(chunks)),
			"start", chunk.Start,
			"end", chunk.End,
			"locations", len(locations),
			"batches", len(batches),
			"batch_size", cfg.BatchSize,
			"concurrency", concurrency,
		)

		type batchResult struct {
			daily  []DailyRecord
			hourly []HourlyRecord
			failed int
		}

		results := make([]batchResult, len(batches))
		sem := make(chan struct{}, concurrency)
		var wg sync.WaitGroup

		for idx, batch := range batches {
			wg.Add(1)
			go func(i int, b []Location) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				payloads, fetchErr := fetcher.FetchForecastBatch(ctx, b, chunk.Start, chunk.End)
				if fetchErr != nil {
					slog.Error("Falha no lote", "batch", i+1, "total_batches", len(batches), "error", fetchErr)
					results[i] = batchResult{failed: len(b)}
					return
				}

				var daily []DailyRecord
				var hourly []HourlyRecord
				for j, loc := range b {
					raw := payloads[j]
					daily = append(daily, FlattenDaily(raw, loc.ID, extractedAt)...)
					if !opts.DailyOnly {
						hourly = append(hourly, FlattenHourly(raw, loc.ID, extractedAt)...)
					}
				}
				slog.Info("Lote concluído", "batch", i+1, "total_batches", len(batches), "locations", len(b))
				results[i] = batchResult{daily: daily, hourly: hourly}
			}(idx, batch)
		}
		wg.Wait()

		var allDaily []DailyRecord
		var allHourly []HourlyRecord
		var failed int
		for _, r := range results {
			allDaily = append(allDaily, r.daily...)
			allHourly = append(allHourly, r.hourly...)
			failed += r.failed
		}

		failureRate := float64(failed) / float64(len(locations))
		totalSummary.FailedCount += failed
		totalSummary.FailureRate = failureRate

		if len(allDaily) == 0 || failureRate > cfg.MaxFailureRate {
			return totalSummary, fmt.Errorf(
				"coleta abortada ANTES de alterar o BigQuery (bloco %s..%s): erros=%d/%d (%.1f%%), limite=%.1f%%, daily=%d",
				chunk.Start,
				chunk.End,
				failed,
				len(locations),
				failureRate*100,
				cfg.MaxFailureRate*100,
				len(allDaily),
			)
		}

		if store == nil {
			store, err = storeFactory(ctx, cfg)
			if err != nil {
				return totalSummary, err
			}
			slog.Info("Preparando dataset BigQuery", "project", cfg.GCPProject, "dataset", cfg.BQDataset)
			if err := store.EnsureDataset(ctx); err != nil {
				return totalSummary, err
			}
			if err := store.EnsureTable(ctx, TableDaily); err != nil {
				return totalSummary, err
			}
			if !opts.DailyOnly {
				if err := store.EnsureTable(ctx, TableHourly); err != nil {
					return totalSummary, err
				}
			}
		}

		if opts.SkipExisting {
			if err := store.InsertDailyMissing(ctx, allDaily); err != nil {
				return totalSummary, err
			}
			if !opts.DailyOnly {
				if err := store.InsertHourlyMissing(ctx, allHourly); err != nil {
					return totalSummary, err
				}
			}
		} else {
			if err := store.DeleteWindow(ctx, TableDaily, chunk.Start, chunk.End, opts.LocationIDs); err != nil {
				return totalSummary, err
			}
			if !opts.DailyOnly {
				if err := store.DeleteWindow(ctx, TableHourly, chunk.Start, chunk.End, opts.LocationIDs); err != nil {
					return totalSummary, err
				}
			}
			if err := store.InsertDaily(ctx, allDaily); err != nil {
				return totalSummary, err
			}
			if !opts.DailyOnly {
				if err := store.InsertHourly(ctx, allHourly); err != nil {
					return totalSummary, err
				}
			}
		}

		totalSummary.DailyCount += len(allDaily)
		totalSummary.HourlyCount += len(allHourly)

		if chunkIdx+1 < len(chunks) && opts.ChunkPause > 0 {
			if err := sleepWithContext(ctx, opts.ChunkPause); err != nil {
				return totalSummary, err
			}
		}
	}

	slog.Info(
		"Ingestão concluída",
		"daily", totalSummary.DailyCount,
		"hourly", totalSummary.HourlyCount,
		"chunks", totalSummary.Chunks,
		"errors", fmt.Sprintf("%d/%d", totalSummary.FailedCount, totalSummary.TotalCount),
	)
	return totalSummary, nil
}
