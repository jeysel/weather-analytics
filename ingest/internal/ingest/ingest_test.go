package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func f64(v float64) *float64  { return &v }
func i64(v int64) *int64      { return &v }
func strPtr(v string) *string { return &v }

func TestChunkLocationsSplitsEvenlyAndRemainder(t *testing.T) {
	locs := make([]Location, 5)
	for i := range locs {
		locs[i] = Location{ID: "c", Lat: -27.0, Lon: -49.0}
	}
	chunks := ChunkLocations(locs, 2)
	if len(chunks) != 3 {
		t.Fatalf("esperado 3 lotes, obtido %d", len(chunks))
	}
	gotLens := []int{len(chunks[0]), len(chunks[1]), len(chunks[2])}
	wantLens := []int{2, 2, 1}
	for i := range wantLens {
		if gotLens[i] != wantLens[i] {
			t.Fatalf("lote %d: esperado %d, obtido %d", i, wantLens[i], gotLens[i])
		}
	}
}

func TestNormTSAddsSecondsAndReplacesT(t *testing.T) {
	if got := NormTS(strPtr("2026-09-01T14:30")); got == nil || *got != "2026-09-01 14:30:00" {
		t.Fatalf("esperado 2026-09-01 14:30:00, obtido %v", got)
	}
	if got := NormTS(strPtr("2026-09-01T14:30:15")); got == nil || *got != "2026-09-01 14:30:15" {
		t.Fatalf("esperado 2026-09-01 14:30:15, obtido %v", got)
	}
	if got := NormTS(nil); got != nil {
		t.Fatalf("esperado nil, obtido %v", *got)
	}
}

func TestFetchForecastBatchNormalizesSingleObjectResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"latitude":-27.6,"daily":{"time":["2026-09-01"]}}`))
	}))
	defer srv.Close()

	client := NewOpenMeteoClient(Config{
		APIBase:        srv.URL,
		APITimeout:     5 * time.Second,
		MaxRetries:     1,
		RetryBaseDelay: 5 * time.Millisecond,
	})

	batch := []Location{{ID: "florianopolis", Lat: -27.6, Lon: -48.5}}
	items, err := client.FetchForecastBatch(context.Background(), batch, "2026-09-01", "2026-09-01")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("esperado 1 item, obtido %d", len(items))
	}
	if items[0].Latitude == nil || *items[0].Latitude != -27.6 {
		t.Fatalf("latitude esperada -27.6, obtida %v", items[0].Latitude)
	}
}

func TestFetchForecastBatchErrorsOnLengthMismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"latitude":-27.6}]`))
	}))
	defer srv.Close()

	client := NewOpenMeteoClient(Config{
		APIBase:        srv.URL,
		APITimeout:     5 * time.Second,
		MaxRetries:     0,
		RetryBaseDelay: 5 * time.Millisecond,
	})

	batch := []Location{
		{ID: "florianopolis", Lat: -27.6, Lon: -48.5},
		{ID: "joinville", Lat: -26.3, Lon: -48.8},
	}
	_, err := client.FetchForecastBatch(context.Background(), batch, "2026-09-01", "2026-09-01")
	if err == nil || !strings.Contains(err.Error(), "retornou 1 itens para lote de 2") {
		t.Fatalf("esperado erro de divergência de tamanho, obtido: %v", err)
	}
}

func TestFetchForecastBatchRetriesTransientStatus(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"latitude":-27.6,"daily":{"time":["2026-09-01"]}}`))
	}))
	defer srv.Close()

	client := NewOpenMeteoClient(Config{
		APIBase:        srv.URL,
		APITimeout:     5 * time.Second,
		MaxRetries:     3,
		RetryBaseDelay: 5 * time.Millisecond,
	})

	batch := []Location{{ID: "florianopolis", Lat: -27.6, Lon: -48.5}}
	items, err := client.FetchForecastBatch(context.Background(), batch, "2026-09-01", "2026-09-01")
	if err != nil {
		t.Fatalf("esperado sucesso após retry, obtido: %v", err)
	}
	if len(items) != 1 || attempts.Load() != 3 {
		t.Fatalf("esperado 3 tentativas e 1 item, obtido attempts=%d len=%d", attempts.Load(), len(items))
	}
}

func TestFlattenDailyAndHourlyRecords(t *testing.T) {
	raw := ForecastPayload{
		Latitude:  f64(-27.6),
		Longitude: f64(-48.5),
		Elevation: f64(10.0),
		Timezone:  strPtr("America/Sao_Paulo"),
		Daily: DailyPayload{
			Time:             []string{"2026-09-01"},
			Temperature2mMax: []*float64{f64(28.5)},
			Temperature2mMin: []*float64{f64(16.2)},
			PrecipitationSum: []*float64{f64(12.4)},
			RainSum:          []*float64{f64(12.4)},
			WindSpeed10mMax:  []*float64{f64(34.0)},
			Sunrise:          []*string{strPtr("2026-09-01T06:25")},
			Sunset:           []*string{strPtr("2026-09-01T18:05")},
			UVIndexMax:       []*float64{f64(7.5)},
		},
		Hourly: HourlyPayload{
			Time:               []string{"2026-09-01T00:00"},
			Temperature2m:      []*float64{f64(18.0)},
			RelativeHumidity2m: []*int64{i64(82)},
			Precipitation:      []*float64{f64(0.0)},
			WindSpeed10m:       []*float64{f64(10.5)},
			WindDirection10m:   []*int64{i64(180)},
			SurfacePressure:    []*float64{f64(1015.2)},
			CloudCover:         []*int64{i64(40)},
			Visibility:         []*float64{f64(10000.0)},
			WeatherCode:        []*int64{i64(2)},
		},
	}

	daily := FlattenDaily(raw, "florianopolis", "2026-09-02T00:00:00Z")
	hourly := FlattenHourly(raw, "florianopolis", "2026-09-02T00:00:00Z")

	if len(daily) != 1 {
		t.Fatalf("esperado 1 daily, obtido %d", len(daily))
	}
	if daily[0].LocationID != "florianopolis" || daily[0].Sunrise == nil || *daily[0].Sunrise != "2026-09-01 06:25:00" {
		t.Fatalf("daily inválido: %+v", daily[0])
	}

	if len(hourly) != 1 {
		t.Fatalf("esperado 1 hourly, obtido %d", len(hourly))
	}
	if hourly[0].Timestamp != "2026-09-01 00:00:00" || hourly[0].WeatherCode == nil || *hourly[0].WeatherCode != 2 {
		t.Fatalf("hourly inválido: %+v", hourly[0])
	}

	// Garante que NDJSON serializa corretamente.
	b, err := json.Marshal(daily[0])
	if err != nil || !strings.Contains(string(b), `"sunrise":"2026-09-01 06:25:00"`) {
		t.Fatalf("serialização daily inesperada: %s err=%v", string(b), err)
	}
}

type fakeFetcher struct {
	fn func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error)
}

func (f *fakeFetcher) FetchForecastBatch(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
	return f.fn(ctx, batch, startDate, endDate)
}

type deleteCall struct {
	table       string
	start       string
	end         string
	locationIDs []string
}

type fakeStore struct {
	mu                   sync.Mutex
	ensureDSCalls        int
	ensureTbls           []string
	deletedTbls          []string
	deleteCalls          []deleteCall
	insertedDaily        int
	insertedHrly         int
	insertedDailyMissing int
	insertedHrlyMissing  int
}

func (s *fakeStore) EnsureDataset(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureDSCalls++
	return nil
}

func (s *fakeStore) EnsureTable(ctx context.Context, tableName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTbls = append(s.ensureTbls, tableName)
	return nil
}

func (s *fakeStore) DeleteWindow(ctx context.Context, tableName, startDate, endDate string, locationIDs []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedTbls = append(s.deletedTbls, tableName)
	copied := append([]string(nil), locationIDs...)
	s.deleteCalls = append(s.deleteCalls, deleteCall{
		table:       tableName,
		start:       startDate,
		end:         endDate,
		locationIDs: copied,
	})
	return nil
}

func (s *fakeStore) InsertDaily(ctx context.Context, records []DailyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insertedDaily += len(records)
	return nil
}

func (s *fakeStore) InsertHourly(ctx context.Context, records []HourlyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insertedHrly += len(records)
	return nil
}

func (s *fakeStore) InsertDailyMissing(ctx context.Context, records []DailyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insertedDailyMissing += len(records)
	return nil
}

func (s *fakeStore) InsertHourlyMissing(ctx context.Context, records []HourlyRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insertedHrlyMissing += len(records)
	return nil
}

func (s *fakeStore) Close() error { return nil }

func TestRunAbortsBeforeTouchingBigQueryWhenFetchFails(t *testing.T) {
	locs := []Location{{ID: "florianopolis", Lat: -27.6, Lon: -48.5}}
	cfg := Config{
		GCPProject:     "test-project",
		BQDataset:      "weather_raw",
		BatchSize:      50,
		MaxFailureRate: 0.10,
		Concurrency:    2,
	}

	fetcher := &fakeFetcher{
		fn: func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
			return nil, errors.New("API down")
		},
	}

	storeCreated := false
	storeFactory := func(ctx context.Context, c Config) (Store, error) {
		storeCreated = true
		return &fakeStore{}, nil
	}

	_, err := Run(context.Background(), cfg, "2026-09-01", "2026-09-02", locs, fetcher, storeFactory)
	if err == nil {
		t.Fatal("esperado erro ao falhar coleta")
	}
	if storeCreated {
		t.Fatal("store BigQuery não deveria ter sido inicializado quando a coleta falhou")
	}
}

func TestRunConcurrentSuccessWritesToStore(t *testing.T) {
	locs := []Location{
		{ID: "florianopolis", Lat: -27.6, Lon: -48.5},
		{ID: "joinville", Lat: -26.3, Lon: -48.8},
		{ID: "blumenau", Lat: -26.9, Lon: -49.0},
	}
	cfg := Config{
		GCPProject:     "test-project",
		BQDataset:      "weather_raw",
		BatchSize:      1,
		MaxFailureRate: 0.10,
		Concurrency:    3,
	}

	fetcher := &fakeFetcher{
		fn: func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
			out := make([]ForecastPayload, len(batch))
			for i := range batch {
				out[i] = ForecastPayload{
					Latitude: f64(batch[i].Lat),
					Daily:    DailyPayload{Time: []string{"2026-09-01"}},
					Hourly:   HourlyPayload{Time: []string{"2026-09-01T00:00", "2026-09-01T01:00"}},
				}
			}
			return out, nil
		},
	}

	store := &fakeStore{}
	storeFactory := func(ctx context.Context, c Config) (Store, error) {
		return store, nil
	}

	summary, err := Run(context.Background(), cfg, "2026-09-01", "2026-09-01", locs, fetcher, storeFactory)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if summary.DailyCount != 3 || summary.HourlyCount != 6 || summary.FailedCount != 0 {
		t.Fatalf("resumo inesperado: %+v", summary)
	}
	if store.ensureDSCalls != 1 || len(store.deletedTbls) != 2 || store.insertedDaily != 3 || store.insertedHrly != 6 {
		t.Fatalf("chamadas no store inesperadas: %+v", store)
	}
}

func TestLoadLocationsFromTempCSV(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "locations.csv")
	content := "location_id,name,latitude,longitude\nflorianopolis,Florianópolis,-27.59,-48.54\n"
	if err := os.WriteFile(csvPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	locs, used, err := LoadLocations(csvPath)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if used != csvPath || len(locs) != 1 || locs[0].ID != "florianopolis" {
		t.Fatalf("resultado inesperado: locs=%+v used=%s", locs, used)
	}
}

func TestFilterLocations(t *testing.T) {
	all := []Location{
		{ID: "florianopolis", Lat: -27.59, Lon: -48.54},
		{ID: "timbo", Lat: -26.82, Lon: -49.27},
		{ID: "tijucas", Lat: -27.24, Lon: -48.63},
	}

	// Sem filtro -> retorna todos e ids nil
	locs, ids, err := FilterLocations(all, "")
	if err != nil || len(locs) != 3 || ids != nil {
		t.Fatalf("sem filtro: locs=%d ids=%v err=%v", len(locs), ids, err)
	}

	// Com filtro válido e duplicado -> deduplica e mantém ordem
	locs, ids, err = FilterLocations(all, "timbo, tijucas, timbo")
	if err != nil || len(locs) != 2 || len(ids) != 2 || ids[0] != "timbo" || ids[1] != "tijucas" {
		t.Fatalf("filtro válido falhou: locs=%+v ids=%v err=%v", locs, ids, err)
	}

	// ID desconhecido -> erro
	if _, _, err := FilterLocations(all, "timbo,cidade_inexistente"); err == nil {
		t.Fatal("esperado erro para location_id desconhecido")
	}
}

func TestDeleteWindowLocationsFilter(t *testing.T) {
	// Sem filtro de locations: SQL diário idêntico ao original
	dmlAll, paramsAll := BuildDeleteWindowSQL("proj.weather_raw.open_meteo_daily", TableDaily, "2026-04-17", "2026-04-20", nil)
	if strings.Contains(dmlAll, "location_id") {
		t.Fatalf("modo diário não deve filtrar location_id: %s", dmlAll)
	}
	if len(paramsAll) != 2 {
		t.Fatalf("esperados 2 parâmetros no modo diário, obtidos %d", len(paramsAll))
	}

	// Com filtro de locations: inclui AND location_id IN UNNEST(@location_ids)
	dmlSel, paramsSel := BuildDeleteWindowSQL("proj.weather_raw.open_meteo_daily", TableDaily, "2021-12-01", "2021-12-31", []string{"timbo", "tijucas"})
	if !strings.Contains(dmlSel, "AND `location_id` IN UNNEST(@location_ids)") {
		t.Fatalf("DELETE seletivo sem filtro de location_id: %s", dmlSel)
	}
	if len(paramsSel) != 3 || paramsSel[2].Name != "location_ids" {
		t.Fatalf("parâmetros inesperados no DELETE seletivo: %+v", paramsSel)
	}
}

func TestRunWithLocationsDoesNotDeleteOthers(t *testing.T) {
	all := []Location{
		{ID: "florianopolis", Lat: -27.59, Lon: -48.54},
		{ID: "timbo", Lat: -26.82, Lon: -49.27},
		{ID: "tijucas", Lat: -27.24, Lon: -48.63},
	}
	filtered, ids, err := FilterLocations(all, "timbo,tijucas")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}

	cfg := Config{GCPProject: "proj", BQDataset: "weather_raw", BatchSize: 50, MaxFailureRate: 0.10, Concurrency: 2}
	fetcher := &fakeFetcher{
		fn: func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
			out := make([]ForecastPayload, len(batch))
			for i := range batch {
				out[i] = ForecastPayload{Daily: DailyPayload{Time: []string{"2026-04-17"}}, Hourly: HourlyPayload{Time: []string{"2026-04-17T00:00"}}}
			}
			return out, nil
		},
	}
	store := &fakeStore{}
	_, err = RunWithOptions(context.Background(), cfg, "2026-04-17", "2026-04-17", filtered, fetcher, func(context.Context, Config) (Store, error) { return store, nil }, RunOptions{LocationIDs: ids})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(store.deleteCalls) != 2 {
		t.Fatalf("esperadas 2 chamadas DeleteWindow (daily + hourly), obtidas %d", len(store.deleteCalls))
	}
	for _, dc := range store.deleteCalls {
		if len(dc.locationIDs) != 2 || dc.locationIDs[0] != "timbo" || dc.locationIDs[1] != "tijucas" {
			t.Fatalf("DeleteWindow não filtrou apenas timbo/tijucas: %+v", dc)
		}
	}
}

func TestValidateDateRange(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

	if _, _, err := ValidateDateRange("2026-04-17", "2026-04-20", now); err != nil {
		t.Fatalf("intervalo válido recusado: %v", err)
	}
	if _, _, err := ValidateDateRange("2026-04-17", "", now); err == nil {
		t.Fatal("esperado erro quando apenas -start é informado")
	}
	if _, _, err := ValidateDateRange("", "2026-04-20", now); err == nil {
		t.Fatal("esperado erro quando apenas -end é informado")
	}
	if _, _, err := ValidateDateRange("17/04/2026", "2026-04-20", now); err == nil {
		t.Fatal("esperado erro para formato inválido")
	}
	if _, _, err := ValidateDateRange("2026-04-20", "2026-04-17", now); err == nil {
		t.Fatal("esperado erro para end < start")
	}
	if _, _, err := ValidateDateRange("2026-12-20", "2026-12-28", now); err == nil {
		t.Fatal("esperado erro para data futura")
	}
}

func TestSplitDateChunks(t *testing.T) {
	chunks, err := SplitDateChunks("2026-06-03", "2026-07-19", 31)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("esperados 2 blocos para 47 dias com chunk=31, obtidos %d: %+v", len(chunks), chunks)
	}
	if chunks[0].Start != "2026-06-03" || chunks[0].End != "2026-07-03" || chunks[1].Start != "2026-07-04" || chunks[1].End != "2026-07-19" {
		t.Fatalf("blocos inesperados: %+v", chunks)
	}
}

func TestRunDryRunDoesNotWrite(t *testing.T) {
	locs := []Location{{ID: "timbo", Lat: -26.82, Lon: -49.27}, {ID: "tijucas", Lat: -27.24, Lon: -48.63}}
	cfg := Config{BatchSize: 1, MaxFailureRate: 0.10, Concurrency: 2}

	fetchCalled := false
	storeCalled := false
	fetcher := &fakeFetcher{fn: func(context.Context, []Location, string, string) ([]ForecastPayload, error) {
		fetchCalled = true
		return nil, nil
	}}
	storeFactory := func(context.Context, Config) (Store, error) {
		storeCalled = true
		return &fakeStore{}, nil
	}

	summary, err := RunWithOptions(context.Background(), cfg, "2026-06-03", "2026-07-19", locs, fetcher, storeFactory, RunOptions{
		LocationIDs: []string{"timbo", "tijucas"},
		DryRun:      true,
		ChunkDays:   31,
	})
	if err != nil {
		t.Fatalf("dry-run falhou: %v", err)
	}
	if fetchCalled || storeCalled {
		t.Fatalf("dry-run não pode chamar fetcher (%v) nem store (%v)", fetchCalled, storeCalled)
	}
	if !summary.DryRun || summary.Chunks != 2 || summary.Batches != 2 || summary.EstimatedCalls != 4 {
		t.Fatalf("resumo dry-run inesperado: %+v", summary)
	}
}

func TestRunSkipExistingDoesNotDelete(t *testing.T) {
	locs := []Location{{ID: "timbo", Lat: -26.82, Lon: -49.27}}
	cfg := Config{GCPProject: "proj", BQDataset: "weather_raw", BatchSize: 50, MaxFailureRate: 0.10, Concurrency: 1}
	fetcher := &fakeFetcher{fn: func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
		return []ForecastPayload{{Daily: DailyPayload{Time: []string{"2026-03-20"}}, Hourly: HourlyPayload{Time: []string{"2026-03-20T00:00"}}}}, nil
	}}
	store := &fakeStore{}
	_, err := RunWithOptions(context.Background(), cfg, "2026-03-20", "2026-03-20", locs, fetcher, func(context.Context, Config) (Store, error) { return store, nil }, RunOptions{SkipExisting: true})
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if len(store.deleteCalls) != 0 {
		t.Fatalf("skip-existing não pode executar DELETE: %+v", store.deleteCalls)
	}
	if store.insertedDailyMissing != 1 || store.insertedHrlyMissing != 1 {
		t.Fatalf("esperado insert missing: daily=%d hourly=%d", store.insertedDailyMissing, store.insertedHrlyMissing)
	}
}

func TestArchiveEndpointOmitsUnsupportedVarsAndKeepsNull(t *testing.T) {
	var gotPath, gotDaily, gotHourly string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotDaily = r.URL.Query().Get("daily")
		gotHourly = r.URL.Query().Get("hourly")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"latitude":-26.82,"daily":{"time":["2021-12-01"],"temperature_2m_max":[29.1]},"hourly":{"time":["2021-12-01T00:00"],"temperature_2m":[19.5]}}`))
	}))
	defer srv.Close()

	client := NewOpenMeteoClient(Config{
		APIBase:        srv.URL + "/v1/archive",
		APITimeout:     5 * time.Second,
		MaxRetries:     0,
		RetryBaseDelay: 5 * time.Millisecond,
	})
	items, err := client.FetchForecastBatch(context.Background(), []Location{{ID: "timbo", Lat: -26.82, Lon: -49.27}}, "2021-12-01", "2021-12-01")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if gotPath != "/v1/archive" {
		t.Fatalf("esperado path /v1/archive, obtido %s", gotPath)
	}
	if strings.Contains(gotDaily, "uv_index_max") || strings.Contains(gotHourly, "visibility") {
		t.Fatalf("archive não deve solicitar uv_index_max nem visibility: daily=%s hourly=%s", gotDaily, gotHourly)
	}
	daily := FlattenDaily(items[0], "timbo", "2026-12-27T00:00:00Z")
	if daily[0].UVIndexMax != nil {
		t.Fatalf("uv_index_max ausente deve permanecer nil, obtido %v", *daily[0].UVIndexMax)
	}
	hourly := FlattenHourly(items[0], "timbo", "2026-12-27T00:00:00Z")
	if hourly[0].Visibility != nil {
		t.Fatalf("visibility ausente deve permanecer nil, obtido %v", *hourly[0].Visibility)
	}
}

func TestRunDailyDefaultBehaviorUnchanged(t *testing.T) {
	locs := []Location{
		{ID: "florianopolis", Lat: -27.59, Lon: -48.54},
		{ID: "joinville", Lat: -26.30, Lon: -48.84},
	}
	cfg := Config{GCPProject: "proj", BQDataset: "weather_raw", BatchSize: 50, MaxFailureRate: 0.10, Concurrency: 2}
	fetcher := &fakeFetcher{fn: func(ctx context.Context, batch []Location, startDate, endDate string) ([]ForecastPayload, error) {
		out := make([]ForecastPayload, len(batch))
		for i := range batch {
			out[i] = ForecastPayload{Daily: DailyPayload{Time: []string{"2026-12-26"}}, Hourly: HourlyPayload{Time: []string{"2026-12-26T00:00"}}}
		}
		return out, nil
	}}
	store := &fakeStore{}
	summary, err := Run(context.Background(), cfg, "2026-12-25", "2026-12-27", locs, fetcher, func(context.Context, Config) (Store, error) { return store, nil })
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if summary.Chunks != 1 || len(store.deleteCalls) != 2 || store.deleteCalls[0].locationIDs != nil || store.insertedDaily != 2 || store.insertedHrly != 2 {
		t.Fatalf("comportamento diário padrão alterado: summary=%+v deletes=%+v", summary, store.deleteCalls)
	}
}

func TestRunDailyOnlySkipsHourlyTableAndRequestParam(t *testing.T) {
	var gotHourlyParam string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHourlyParam = r.URL.Query().Get("hourly")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"latitude":-26.82,"daily":{"time":["2021-12-01"],"temperature_2m_max":[29.1]}}`))
	}))
	defer srv.Close()

	cfg := Config{
		APIBase:        srv.URL + "/v1/archive",
		APITimeout:     5 * time.Second,
		GCPProject:     "proj",
		BQDataset:      "weather_raw",
		BatchSize:      50,
		MaxFailureRate: 0.10,
		Concurrency:    1,
	}
	client := NewOpenMeteoClient(cfg)
	client.DailyOnly = true

	store := &fakeStore{}
	locs := []Location{{ID: "timbo", Lat: -26.82, Lon: -49.27}}
	summary, err := RunWithOptions(context.Background(), cfg, "2021-12-01", "2021-12-01", locs, client, func(context.Context, Config) (Store, error) { return store, nil }, RunOptions{
		LocationIDs:  []string{"timbo"},
		SkipExisting: true,
		DailyOnly:    true,
		Now:          time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("esperado sucesso em -daily-only para 2021, obtido: %v", err)
	}
	if gotHourlyParam != "" {
		t.Fatalf("em -daily-only não deve enviar parâmetro hourly, obtido: %q", gotHourlyParam)
	}
	if summary.DailyCount != 1 || summary.HourlyCount != 0 {
		t.Fatalf("resumo inesperado em -daily-only: %+v", summary)
	}
	if len(store.ensureTbls) != 1 || store.ensureTbls[0] != TableDaily {
		t.Fatalf("não deveria tocar em open_meteo_hourly: ensureTbls=%v", store.ensureTbls)
	}
	if store.insertedDailyMissing != 1 || store.insertedHrlyMissing != 0 {
		t.Fatalf("inserts inesperados em -daily-only: dailyMissing=%d hourlyMissing=%d", store.insertedDailyMissing, store.insertedHrlyMissing)
	}
}

func TestRunRejectsHourlyOlderThanRetentionWithoutDailyOnly(t *testing.T) {
	cfg := Config{GCPProject: "proj", BQDataset: "weather_raw", BatchSize: 50, MaxFailureRate: 0.10, Concurrency: 1}
	locs := []Location{{ID: "timbo", Lat: -26.82, Lon: -49.27}}
	storeCalled := false
	_, err := RunWithOptions(
		context.Background(),
		cfg,
		"2021-12-01",
		"2021-12-31",
		locs,
		&fakeFetcher{fn: func(context.Context, []Location, string, string) ([]ForecastPayload, error) {
			t.Fatal("fetcher não deveria ser chamado quando retenção horária é violada")
			return nil, nil
		}},
		func(context.Context, Config) (Store, error) {
			storeCalled = true
			return &fakeStore{}, nil
		},
		RunOptions{
			LocationIDs: []string{"timbo"},
			DailyOnly:   false,
			Now:         time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC),
		},
	)
	if err == nil || !strings.Contains(err.Error(), "-daily-only") {
		t.Fatalf("esperado erro orientando -daily-only, obtido: %v", err)
	}
	if storeCalled {
		t.Fatal("store não deveria ter sido aberto")
	}
}
