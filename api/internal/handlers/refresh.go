package handlers

import (
	"context"
	"log/slog"
	"time"
)

const (
	// RefreshInterval é o intervalo da renovação dos metadados em segundo plano (spec 047).
	RefreshInterval = 30 * time.Minute
	// RefreshRetry é a espera até a nova tentativa depois de uma falha.
	RefreshRetry = time.Minute

	refreshTimeout = time.Minute
)

// RunRefresher renova os metadados da tabela diária e aquece o resumo da Home até
// ctx ser cancelado, para que o visitante não espere por essas consultas.
// Em caso de falha, o último valor conhecido continua valendo.
func (s *Service) RunRefresher(ctx context.Context, interval, retry time.Duration) {
	for {
		wait := interval
		if err := s.refreshOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("Falha na renovação do cache em segundo plano", "error", err)
			wait = retry
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *Service) refreshOnce(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	if err := s.bq.RefreshMeta(ctx, tableDaily); err != nil {
		return err
	}
	// Só consulta o BigQuery se a coleta mudou: a chave do cache é a própria coleta.
	var firstErr error
	if _, err := s.getHomeResumoCached(ctx); err != nil {
		firstErr = err
	}
	if _, err := s.getPipelineHealthCached(ctx); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}
