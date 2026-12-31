package bq

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"reflect"
	"sync"
	"time"

	"cloud.google.com/go/bigquery"
	"cloud.google.com/go/civil"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"github.com/jeysel/weather-analytics/api/internal/config"
)

// QueryRunner abstrai o acesso ao BigQuery para permitir testes determinísticos sem GCP.
type QueryRunner interface {
	Tbl(name string, seeds bool) (string, error)
	QueryInto(ctx context.Context, sql string, params map[string]any, dest any) error
	MaxDate(ctx context.Context, table string) (*string, error)
	MinDate(ctx context.Context, table string) (*string, error)
	LastExtractedAt(ctx context.Context, table string) (*string, error)
	RefreshMeta(ctx context.Context, table string) error
	Ready(ctx context.Context) error
	Close() error
}

const (
	ReadySuccessTTL = 60 * time.Second
	ReadyFailureTTL = 15 * time.Second
	// MetaMaxStale é por quanto tempo o valor renovado em segundo plano vale se as
	// renovações seguintes falharem; depois disso a consulta volta a ser feita no pedido.
	MetaMaxStale     = 6 * time.Hour
	ReadyTimeout     = 3 * time.Second
	MaxQueryRowsWarn = 10_000
)

type queryOpKey struct{}

// WithQueryOp associa um nome fixo de operação ao contexto para logging seguro
// de consultas ao BigQuery (sem SQL, parâmetros, IP, projeto ou credenciais).
func WithQueryOp(ctx context.Context, op string) context.Context {
	return context.WithValue(ctx, queryOpKey{}, op)
}

func queryOpFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(queryOpKey{}).(string); ok && v != "" {
		return v
	}
	return "bq_query"
}

func logQueryMetrics(op string, rows int, duration time.Duration) {
	ms := duration.Milliseconds()
	if rows > MaxQueryRowsWarn {
		slog.Warn("bq_query_high_rows", "op", op, "rows", rows, "duration_ms", ms, "limit", MaxQueryRowsWarn)
		return
	}
	slog.Info("bq_query", "op", op, "rows", rows, "duration_ms", ms)
}

type readyFlight struct {
	done chan struct{}
	err  error
}

type cacheEntry struct {
	expiresAt time.Time
	value     *string
}

// Client encapsula o *bigquery.Client (inicialização lazy/singleton thread-safe),
// MaxBytesBilled explícito e cache TTL em memória para metadados de data e readiness.
type Client struct {
	cfg config.Config

	initMu sync.Mutex
	client *bigquery.Client

	metaMu      sync.RWMutex
	metaCache   map[string]cacheEntry
	nowFunc     func() time.Time
	metaQueryFn func(ctx context.Context, sql string) (*string, error)
	metaSnapFn  func(ctx context.Context, sql string) (metaSnapshot, error)

	readyMu      sync.Mutex
	readyExpires time.Time
	readyErr     error
	readyInFl    *readyFlight
	readyProbeFn func(ctx context.Context) error
}

// NewClient cria o wrapper de BigQuery sem abrir conexão imediata (permite boot
// de /health e testes sem credenciais GCP).
func NewClient(cfg config.Config) *Client {
	return &Client{
		cfg:       cfg,
		metaCache: make(map[string]cacheEntry),
		nowFunc:   time.Now,
	}
}

func (c *Client) getClient(ctx context.Context) (*bigquery.Client, error) {
	c.initMu.Lock()
	defer c.initMu.Unlock()

	if c.client != nil {
		return c.client, nil
	}
	if c.cfg.GCPProject == "" {
		return nil, errors.New("GCP_PROJECT_ID não definido")
	}
	var opts []option.ClientOption
	if c.cfg.BQEndpoint != "" {
		opts = append(opts, option.WithEndpoint(c.cfg.BQEndpoint), option.WithoutAuthentication())
	} else {
		if c.cfg.CredentialsPath == "" {
			return nil, errors.New("GOOGLE_APPLICATION_CREDENTIALS_API não definido")
		}
		opts = append(opts, option.WithCredentialsFile(c.cfg.CredentialsPath))
	}

	cl, err := bigquery.NewClient(ctx, c.cfg.GCPProject, opts...)
	if err != nil {
		return nil, fmt.Errorf("erro criando cliente BigQuery: %w", err)
	}
	if c.cfg.BQLocation != "" {
		cl.Location = c.cfg.BQLocation
	}
	c.client = cl
	return c.client, nil
}

func (c *Client) Close() error {
	c.initMu.Lock()
	defer c.initMu.Unlock()
	if c.client != nil {
		err := c.client.Close()
		c.client = nil
		return err
	}
	return nil
}

// Tbl devolve a referência totalmente qualificada entre crases (`project.dataset.table`).
func (c *Client) Tbl(name string, seeds bool) (string, error) {
	if c.cfg.GCPProject == "" {
		return "", errors.New("GCP_PROJECT_ID não definido")
	}
	ds := c.cfg.BQDataset
	if seeds {
		ds = c.cfg.BQSeedsDataset
	}
	return fmt.Sprintf("`%s.%s.%s`", c.cfg.GCPProject, ds, name), nil
}

// QueryInto executa SQL parametrizado (@param) com MaximumBytesBilled explícito
// e popula `dest` (ponteiro para slice de structs com tags `bigquery:"..."`).
func (c *Client) QueryInto(ctx context.Context, sql string, params map[string]any, dest any) error {
	destVal := reflect.ValueOf(dest)
	if destVal.Kind() != reflect.Ptr || destVal.Elem().Kind() != reflect.Slice {
		return errors.New("dest deve ser ponteiro para slice")
	}

	cl, err := c.getClient(ctx)
	if err != nil {
		return err
	}

	q := cl.Query(sql)
	q.MaxBytesBilled = c.cfg.MaxBytesBilled
	if c.cfg.BQLocation != "" {
		q.Location = c.cfg.BQLocation
	}
	if len(params) > 0 {
		bqParams := make([]bigquery.QueryParameter, 0, len(params))
		for k, v := range params {
			bqParams = append(bqParams, bigquery.QueryParameter{Name: k, Value: v})
		}
		q.Parameters = bqParams
	}

	start := time.Now()
	op := queryOpFromContext(ctx)

	it, err := q.Read(ctx)
	if err != nil {
		logQueryMetrics(op, 0, time.Since(start))
		return fmt.Errorf("erro executando query BigQuery: %w", err)
	}

	sliceVal := destVal.Elem()
	elemType := sliceVal.Type().Elem()
	rowCount := 0
	for {
		elemPtr := reflect.New(elemType)
		loader := &structLoader{target: elemPtr.Elem()}
		err := it.Next(loader)
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			logQueryMetrics(op, rowCount, time.Since(start))
			return fmt.Errorf("erro lendo linha BigQuery: %w", err)
		}
		sliceVal = reflect.Append(sliceVal, elemPtr.Elem())
		rowCount++
	}
	destVal.Elem().Set(sliceVal)
	logQueryMetrics(op, rowCount, time.Since(start))
	return nil
}

type metaRow struct {
	Val bigquery.NullString `bigquery:"val"`
}

func (c *Client) cachedMeta(ctx context.Context, kind, table, expr, whereClause string) (*string, error) {
	key := kind + ":" + table
	now := c.nowFunc()

	if c.cfg.MetaTTL > 0 {
		c.metaMu.RLock()
		entry, ok := c.metaCache[key]
		c.metaMu.RUnlock()
		if ok && entry.expiresAt.After(now) {
			return cloneStrPtr(entry.value), nil
		}
	}

	tblRef, err := c.Tbl(table, false)
	if err != nil {
		return nil, err
	}
	sql := fmt.Sprintf("SELECT %s AS val FROM %s", expr, tblRef)
	if whereClause != "" {
		sql += " WHERE " + whereClause
	}

	var val *string
	if c.metaQueryFn != nil {
		val, err = c.metaQueryFn(ctx, sql)
		if err != nil {
			return nil, err
		}
	} else {
		var rows []metaRow
		if err := c.QueryInto(WithQueryOp(ctx, "meta_"+kind), sql, nil, &rows); err != nil {
			return nil, err
		}
		if len(rows) > 0 && rows[0].Val.Valid {
			s := rows[0].Val.StringVal
			val = &s
		}
	}

	if c.cfg.MetaTTL > 0 {
		expires := now.Add(c.cfg.MetaTTL)
		c.metaMu.Lock()
		// Não encurta a validade gravada por RefreshMeta durante esta consulta.
		if cur, ok := c.metaCache[key]; !ok || cur.expiresAt.Before(expires) {
			c.metaCache[key] = cacheEntry{expiresAt: expires, value: cloneStrPtr(val)}
		}
		c.metaMu.Unlock()
	}
	return val, nil
}

// ClosedDayWhereClause define o dia fechado ancorado no dado gravado (spec 039):
// exclui o dia corrente cuja coleta roda pela manhã com previsão parcial.
const ClosedDayWhereClause = "date < DATE(_extracted_at, 'America/Sao_Paulo')"

const lastExtractedExpr = "FORMAT_TIMESTAMP('%FT%H:%M:%E6SZ', MAX(_extracted_at), 'UTC')"

// MaxDate retorna o maior date fechado (para mart_climate__daily_facts) ou MAX(date)
// em formato "YYYY-MM-DD" com cache TTL thread-safe.
func (c *Client) MaxDate(ctx context.Context, table string) (*string, error) {
	where := ""
	if table == "mart_climate__daily_facts" {
		where = ClosedDayWhereClause
	}
	return c.cachedMeta(ctx, "max_date", table, "CAST(MAX(date) AS STRING)", where)
}

// MinDate retorna MIN(date) em formato "YYYY-MM-DD" com cache TTL thread-safe.
func (c *Client) MinDate(ctx context.Context, table string) (*string, error) {
	return c.cachedMeta(ctx, "min_date", table, "CAST(MIN(date) AS STRING)", "")
}

// LastExtractedAt retorna o instante da coleta mais recente (MAX(_extracted_at), UTC)
// com cache TTL thread-safe. Muda a cada carga ou recarga, mesmo sem mudar o dia fechado.
func (c *Client) LastExtractedAt(ctx context.Context, table string) (*string, error) {
	return c.cachedMeta(ctx, "last_extracted_at", table, lastExtractedExpr, "")
}

type metaSnapshot struct {
	MaxDate       bigquery.NullString `bigquery:"max_date"`
	MinDate       bigquery.NullString `bigquery:"min_date"`
	LastExtracted bigquery.NullString `bigquery:"last_extracted_at"`
}

// RefreshMeta lê em uma única consulta os metadados que MaxDate, MinDate e
// LastExtractedAt devolvem e os troca juntos no cache (spec 047). Em caso de erro,
// ou se a tabela vier vazia, os valores anteriores são mantidos.
func (c *Client) RefreshMeta(ctx context.Context, table string) error {
	tblRef, err := c.Tbl(table, false)
	if err != nil {
		return err
	}
	maxExpr := "date"
	if table == "mart_climate__daily_facts" {
		maxExpr = "IF(" + ClosedDayWhereClause + ", date, NULL)"
	}
	sql := fmt.Sprintf("SELECT CAST(MAX(%s) AS STRING) AS max_date, CAST(MIN(date) AS STRING) AS min_date, %s AS last_extracted_at FROM %s",
		maxExpr, lastExtractedExpr, tblRef)

	var snap metaSnapshot
	if c.metaSnapFn != nil {
		if snap, err = c.metaSnapFn(ctx, sql); err != nil {
			return err
		}
	} else {
		var rows []metaSnapshot
		if err := c.QueryInto(WithQueryOp(ctx, "meta_refresh"), sql, nil, &rows); err != nil {
			return err
		}
		if len(rows) > 0 {
			snap = rows[0]
		}
	}
	if !snap.MaxDate.Valid || !snap.MinDate.Valid || !snap.LastExtracted.Valid {
		return fmt.Errorf("metadados incompletos em %s", table)
	}

	expires := c.nowFunc().Add(MetaMaxStale)
	c.metaMu.Lock()
	defer c.metaMu.Unlock()
	for kind, val := range map[string]string{
		"max_date":          snap.MaxDate.StringVal,
		"min_date":          snap.MinDate.StringVal,
		"last_extracted_at": snap.LastExtracted.StringVal,
	} {
		c.metaCache[kind+":"+table] = cacheEntry{expiresAt: expires, value: &val}
	}
	return nil
}

// Ready testa conectividade com BigQuery (SELECT 1, 0 bytes, timeout 3s),
// com cache (60s sucesso / 15s falha) e coalescing de chamadas simultâneas (spec 032).
func (c *Client) Ready(ctx context.Context) error {
	now := c.nowFunc()

	c.readyMu.Lock()
	if now.Before(c.readyExpires) {
		err := c.readyErr
		c.readyMu.Unlock()
		return err
	}
	if c.readyInFl != nil {
		fl := c.readyInFl
		c.readyMu.Unlock()
		select {
		case <-fl.done:
			return fl.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	fl := &readyFlight{done: make(chan struct{})}
	c.readyInFl = fl
	probeFn := c.readyProbeFn
	c.readyMu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx, ReadyTimeout)
	defer cancel()

	var err error
	if probeFn != nil {
		err = probeFn(probeCtx)
	} else {
		err = c.probeSelect1(probeCtx)
	}

	ttl := ReadySuccessTTL
	if err != nil {
		ttl = ReadyFailureTTL
	}

	c.readyMu.Lock()
	c.readyErr = err
	c.readyExpires = c.nowFunc().Add(ttl)
	fl.err = err
	close(fl.done)
	c.readyInFl = nil
	c.readyMu.Unlock()

	return err
}

func (c *Client) probeSelect1(ctx context.Context) error {
	cl, err := c.getClient(ctx)
	if err != nil {
		return err
	}
	q := cl.Query("SELECT 1")
	q.Labels = map[string]string{"probe": "readiness"}
	if c.cfg.BQLocation != "" {
		q.Location = c.cfg.BQLocation
	}
	it, err := q.Read(ctx)
	if err != nil {
		return err
	}
	var vals []bigquery.Value
	err = it.Next(&vals)
	if errors.Is(err, iterator.Done) {
		return nil
	}
	return err
}

// ParseCivilDate converte "YYYY-MM-DD" para civil.Date (parâmetro DATE nativo do BigQuery).
func ParseCivilDate(s string) (civil.Date, error) {
	return civil.ParseDate(s)
}

// NullFloatPtr converte bigquery.NullFloat64 para *float64 (nil se inválido/NaN).
func NullFloatPtr(n bigquery.NullFloat64) *float64 {
	if !n.Valid || math.IsNaN(n.Float64) || math.IsInf(n.Float64, 0) {
		return nil
	}
	v := n.Float64
	return &v
}

// NullStrPtr converte bigquery.NullString para *string.
func NullStrPtr(n bigquery.NullString) *string {
	if !n.Valid {
		return nil
	}
	v := n.StringVal
	return &v
}

// NullDatePtr converte bigquery.NullDate para *string ("YYYY-MM-DD").
func NullDatePtr(n bigquery.NullDate) *string {
	if !n.Valid {
		return nil
	}
	v := n.Date.String()
	return &v
}

// NullTimePtr converte bigquery.NullTimestamp para *time.Time (UTC).
func NullTimePtr(n bigquery.NullTimestamp) *time.Time {
	if !n.Valid {
		return nil
	}
	v := n.Timestamp.UTC()
	return &v
}

func cloneStrPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
