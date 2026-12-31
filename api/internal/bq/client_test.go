package bq

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"math/big"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"

	"github.com/jeysel/weather-analytics/api/internal/config"
)

func TestTblQualifiesDatasetAndSeeds(t *testing.T) {
	cl := NewClient(config.Config{
		GCPProject:     "proj-test",
		BQDataset:      "marts",
		BQSeedsDataset: "seeds",
	})
	got, err := cl.Tbl("mart_climate__daily_facts", false)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if got != "`proj-test.marts.mart_climate__daily_facts`" {
		t.Fatalf("esperado `proj-test.marts.mart_climate__daily_facts`, obtido %s", got)
	}

	gotSeed, err := cl.Tbl("locations", true)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if gotSeed != "`proj-test.seeds.locations`" {
		t.Fatalf("esperado `proj-test.seeds.locations`, obtido %s", gotSeed)
	}
}

func TestTblRequiresProject(t *testing.T) {
	cl := NewClient(config.Config{BQDataset: "marts"})
	if _, err := cl.Tbl("x", false); err == nil {
		t.Fatal("esperado erro quando GCP_PROJECT_ID está vazio")
	}
}

func TestNullHelpers(t *testing.T) {
	if p := NullFloatPtr(bigquery.NullFloat64{Valid: false}); p != nil {
		t.Fatalf("esperado nil, obtido %v", *p)
	}
	if p := NullFloatPtr(bigquery.NullFloat64{Float64: 23.5, Valid: true}); p == nil || *p != 23.5 {
		t.Fatalf("esperado 23.5, obtido %v", p)
	}
	if p := NullDatePtr(bigquery.NullDate{Date: civil.Date{Year: 2026, Month: 9, Day: 1}, Valid: true}); p == nil || *p != "2026-09-01" {
		t.Fatalf("esperado 2026-09-01, obtido %v", p)
	}
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	if p := NullTimePtr(bigquery.NullTimestamp{Timestamp: now, Valid: true}); p == nil || !p.Equal(now) {
		t.Fatalf("esperado %v, obtido %v", now, p)
	}
}

func TestStructLoaderHandlesNumericRatAndNestedStruct(t *testing.T) {
	type nested struct {
		City  bigquery.NullString  `bigquery:"city_name"`
		Date  bigquery.NullDate    `bigquery:"date"`
		Valor bigquery.NullFloat64 `bigquery:"valor"`
	}
	type row struct {
		Estacao string               `bigquery:"estacao"`
		Media   bigquery.NullFloat64 `bigquery:"temp_max_media"`
		NilVal  bigquery.NullFloat64 `bigquery:"nil_val"`
		Rec     *nested              `bigquery:"maior_temp_max"`
	}

	schema := bigquery.Schema{
		{Name: "estacao", Type: bigquery.StringFieldType},
		{Name: "temp_max_media", Type: bigquery.NumericFieldType},
		{Name: "nil_val", Type: bigquery.NumericFieldType},
		{
			Name: "maior_temp_max",
			Type: bigquery.RecordFieldType,
			Schema: bigquery.Schema{
				{Name: "city_name", Type: bigquery.StringFieldType},
				{Name: "date", Type: bigquery.DateFieldType},
				{Name: "valor", Type: bigquery.NumericFieldType},
			},
		},
	}

	d := civil.Date{Year: 2026, Month: 12, Day: 12}
	values := []bigquery.Value{
		"Verão",
		big.NewRat(291, 10),
		nil,
		[]bigquery.Value{"Joinville", d, big.NewRat(384, 10)},
	}

	var got row
	loader := &structLoader{target: reflect.ValueOf(&got).Elem()}
	if err := loader.Load(values, schema); err != nil {
		t.Fatalf("Load falhou: %v", err)
	}
	if got.Estacao != "Verão" || !got.Media.Valid || got.Media.Float64 != 29.1 {
		t.Fatalf("campos raiz inesperados: %+v", got)
	}
	if got.NilVal.Valid {
		t.Fatalf("esperado NilVal inválido, obtido %+v", got.NilVal)
	}
	if got.Rec == nil || got.Rec.City.StringVal != "Joinville" || got.Rec.Valor.Float64 != 38.4 || got.Rec.Date.Date != d {
		t.Fatalf("struct aninhado inesperado: %+v", got.Rec)
	}
}

func TestReadyCoalesces20ConcurrentCallsAndCaches(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	var calls atomic.Int32
	var probeErr error

	cl := NewClient(config.Config{})
	cl.nowFunc = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	cl.readyProbeFn = func(ctx context.Context) error {
		calls.Add(1)
		time.Sleep(25 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		return probeErr
	}

	// 20 chamadas simultâneas devem gerar apenas 1 verificação (spec 032).
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := cl.Ready(context.Background()); err != nil {
				t.Errorf("erro inesperado em Ready: %v", err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("esperado 1 chamada de probe para 20 concorrentes, obtido %d", calls.Load())
	}

	// Dentro de 60s, usa cache.
	mu.Lock()
	now = now.Add(30 * time.Second)
	mu.Unlock()
	if err := cl.Ready(context.Background()); err != nil {
		t.Fatalf("erro inesperado no cache: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("esperado reaproveitamento de cache (1 chamada), obtido %d", calls.Load())
	}

	// Após 60s, falha é cacheada por 15s.
	mu.Lock()
	now = now.Add(31 * time.Second)
	probeErr = errors.New("secret-project-id /app/secrets/key.json failed")
	mu.Unlock()
	if err := cl.Ready(context.Background()); err == nil {
		t.Fatal("esperado erro de readiness")
	}
	if calls.Load() != 2 {
		t.Fatalf("esperado 2 chamadas, obtido %d", calls.Load())
	}
	mu.Lock()
	now = now.Add(10 * time.Second)
	mu.Unlock()
	if err := cl.Ready(context.Background()); err == nil {
		t.Fatal("esperado erro cacheado dentro de 15s")
	}
	if calls.Load() != 2 {
		t.Fatalf("esperado erro cacheado (2 chamadas), obtido %d", calls.Load())
	}
}

func TestMaxClosedDateQueryAndCache(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	var queries []string

	cl := NewClient(config.Config{
		GCPProject: "proj-test",
		BQDataset:  "marts",
		MetaTTL:    5 * time.Minute,
	})
	cl.nowFunc = func() time.Time { return now }
	cl.metaQueryFn = func(_ context.Context, sql string) (*string, error) {
		queries = append(queries, sql)
		v := "2026-12-26"
		return &v, nil
	}

	got, err := cl.MaxDate(context.Background(), "mart_climate__daily_facts")
	if err != nil || got == nil || *got != "2026-12-26" {
		t.Fatalf("MaxDate diário inesperado: val=%v err=%v", got, err)
	}
	if len(queries) != 1 || !containsSubstr(queries[0], ClosedDayWhereClause) {
		t.Fatalf("esperado filtro de dia fechado na SQL diária, obtido: %v", queries)
	}

	// Segunda chamada dentro do TTL usa cache.
	if _, err := cl.MaxDate(context.Background(), "mart_climate__daily_facts"); err != nil {
		t.Fatal(err)
	}
	if len(queries) != 1 {
		t.Fatalf("esperado hit no cache TTL (1 query), obtido %d", len(queries))
	}

	// Após TTL, reexecuta.
	now = now.Add(6 * time.Minute)
	if _, err := cl.MaxDate(context.Background(), "mart_climate__daily_facts"); err != nil {
		t.Fatal(err)
	}
	if len(queries) != 2 {
		t.Fatalf("esperado refresh após TTL (2 queries), obtido %d", len(queries))
	}

	// Outra tabela não aplica WHERE de _extracted_at.
	if _, err := cl.MaxDate(context.Background(), "mart_climate__alerts"); err != nil {
		t.Fatal(err)
	}
	if len(queries) != 3 || containsSubstr(queries[2], ClosedDayWhereClause) {
		t.Fatalf("tabela não diária não deve incluir filtro _extracted_at: %v", queries[2])
	}
}

func TestLastExtractedAtQueryAndCache(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	var queries []string
	cl := NewClient(config.Config{GCPProject: "proj-test", BQDataset: "marts", MetaTTL: 5 * time.Minute})
	cl.nowFunc = func() time.Time { return now }
	cl.metaQueryFn = func(_ context.Context, sql string) (*string, error) {
		queries = append(queries, sql)
		v := "2026-12-28T12:05:05.000000Z"
		return &v, nil
	}
	for i := 0; i < 2; i++ {
		got, err := cl.LastExtractedAt(context.Background(), "mart_climate__daily_facts")
		if err != nil || got == nil || *got != "2026-12-28T12:05:05.000000Z" {
			t.Fatalf("LastExtractedAt inesperado: val=%v err=%v", got, err)
		}
	}
	if len(queries) != 1 || !containsSubstr(queries[0], "MAX(_extracted_at)") {
		t.Fatalf("esperada 1 consulta com MAX(_extracted_at) dentro do TTL, obtido: %v", queries)
	}
}

func containsSubstr(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestLogQueryMetricsSafeAndWarnsAbove10k(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	defer slog.SetDefault(prev)

	logQueryMetrics("dias_sem_chuva", 295, 42*time.Millisecond)
	logQueryMetrics("legacy_scan", 107675, 850*time.Millisecond)

	out := buf.String()
	if !containsSubstr(out, "level=INFO") || !containsSubstr(out, "op=dias_sem_chuva") || !containsSubstr(out, "rows=295") || !containsSubstr(out, "duration_ms=42") {
		t.Fatalf("log INFO esperado ausente: %s", out)
	}
	if !containsSubstr(out, "level=WARN") || !containsSubstr(out, "bq_query_high_rows") || !containsSubstr(out, "op=legacy_scan") || !containsSubstr(out, "rows=107675") {
		t.Fatalf("log WARN >10k linhas ausente: %s", out)
	}
}

func TestRefreshMetaReplacesTogetherAndKeepsLastOnFailure(t *testing.T) {
	const table = "mart_climate__daily_facts"
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	cl := NewClient(config.Config{GCPProject: "proj-test", BQDataset: "marts", MetaTTL: 5 * time.Minute})
	cl.nowFunc = func() time.Time { return now }
	blocking := 0
	cl.metaQueryFn = func(_ context.Context, _ string) (*string, error) {
		blocking++
		return nil, errors.New("o visitante não deveria consultar")
	}
	str := func(s string) bigquery.NullString { return bigquery.NullString{StringVal: s, Valid: true} }
	var fail error
	snap := metaSnapshot{MaxDate: str("2026-12-30"), MinDate: str("2021-01-01"), LastExtracted: str("v1")}
	cl.metaSnapFn = func(_ context.Context, sql string) (metaSnapshot, error) {
		if !containsSubstr(sql, "IF("+ClosedDayWhereClause+", date, NULL)") {
			t.Fatalf("esperado filtro de dia fechado: %s", sql)
		}
		return snap, fail
	}
	check := func(wantMax, wantExtracted string) {
		t.Helper()
		ctx := context.Background()
		maxD, err1 := cl.MaxDate(ctx, table)
		minD, err2 := cl.MinDate(ctx, table)
		ext, err3 := cl.LastExtractedAt(ctx, table)
		if err1 != nil || err2 != nil || err3 != nil || *maxD != wantMax || *minD != "2021-01-01" || *ext != wantExtracted {
			t.Fatalf("metadados inesperados: %v %v %v (%v %v %v)", maxD, minD, ext, err1, err2, err3)
		}
	}

	if err := cl.RefreshMeta(context.Background(), table); err != nil {
		t.Fatal(err)
	}
	now = now.Add(29 * time.Minute) // além do MetaTTL
	check("2026-12-30", "v1")

	fail = errors.New("BigQuery fora do ar")
	if err := cl.RefreshMeta(context.Background(), table); err == nil {
		t.Fatal("a falha deveria ser devolvida")
	}
	check("2026-12-30", "v1")

	fail, snap = nil, metaSnapshot{}
	if err := cl.RefreshMeta(context.Background(), table); err == nil {
		t.Fatal("tabela vazia não deveria apagar os metadados")
	}
	check("2026-12-30", "v1")

	snap = metaSnapshot{MaxDate: str("2026-12-31"), MinDate: str("2021-01-01"), LastExtracted: str("v2")}
	if err := cl.RefreshMeta(context.Background(), table); err != nil {
		t.Fatal(err)
	}
	check("2026-12-31", "v2")
	if blocking != 0 {
		t.Fatalf("esperadas 0 consultas no pedido, obtidas %d", blocking)
	}

	now = now.Add(MetaMaxStale + time.Second)
	if _, err := cl.MaxDate(context.Background(), table); err == nil || blocking != 1 {
		t.Fatal("depois de MetaMaxStale o pedido deveria voltar a consultar")
	}
}
