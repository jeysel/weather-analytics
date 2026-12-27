package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"time"

	"github.com/jeysel/weather-analytics/ingest/internal/ingest"
)

func main() {
	days := flag.Int("days", 2, "Janela de coleta em dias (padrão: 2)")
	startFlag := flag.String("start", "", "Data inicial backfill: YYYY-MM-DD (exige -end)")
	endFlag := flag.String("end", "", "Data final backfill: YYYY-MM-DD (exige -start)")
	locationsFlag := flag.String("locations", "", "Lista separada por vírgulas de location_id para recarga seletiva")
	dryRunFlag := flag.Bool("dry-run", false, "Simula a execução (período, municípios, blocos e chamadas) sem gravar")
	skipExistingFlag := flag.Bool("skip-existing", false, "Insere apenas registros ausentes sem executar DELETE (ex.: janela de aquecimento)")
	dailyOnlyFlag := flag.Bool("daily-only", false, "Carrega apenas dados diários (open_meteo_daily), sem consultar nem gravar open_meteo_hourly")
	chunkDaysFlag := flag.Int("chunk-days", 0, "Divide períodos longos em blocos de N dias (padrão: 31 em backfill, 0 no modo diário)")
	flag.Parse()

	cfg := ingest.ConfigFromEnv()

	startDate := *startFlag
	endDate := *endFlag
	isBackfill := startDate != "" || endDate != ""

	if isBackfill {
		if _, _, err := ingest.ValidateDateRange(startDate, endDate, time.Now()); err != nil {
			slog.Error("Parâmetros de período inválidos", "error", err)
			os.Exit(1)
		}
	} else {
		today := time.Now()
		endDate = today.Format("2006-01-02")
		startDate = today.AddDate(0, 0, -*days).Format("2006-01-02")
	}

	allLocations, _, err := ingest.LoadLocations(cfg.LocationsCSV)
	if err != nil {
		slog.Error("Erro carregando localidades", "error", err)
		os.Exit(1)
	}

	locations, locationIDs, err := ingest.FilterLocations(allLocations, *locationsFlag)
	if err != nil {
		slog.Error("Erro filtrando localidades", "error", err)
		os.Exit(1)
	}

	chunkDays := *chunkDaysFlag
	var chunkPause time.Duration
	if isBackfill && chunkDays == 0 {
		chunkDays = ingest.DefaultChunkDays
		chunkPause = 1 * time.Second
	}

	opts := ingest.RunOptions{
		LocationIDs:  locationIDs,
		DryRun:       *dryRunFlag,
		SkipExisting: *skipExistingFlag,
		DailyOnly:    *dailyOnlyFlag,
		ChunkDays:    chunkDays,
		ChunkPause:   chunkPause,
	}

	fetcher := ingest.NewOpenMeteoClient(cfg)
	fetcher.DailyOnly = *dailyOnlyFlag
	storeFactory := func(ctx context.Context, c ingest.Config) (ingest.Store, error) {
		return ingest.NewBQStore(ctx, c)
	}

	if _, err := ingest.RunWithOptions(context.Background(), cfg, startDate, endDate, locations, fetcher, storeFactory, opts); err != nil {
		slog.Error("Falha na ingestão", "error", err)
		os.Exit(1)
	}
}
