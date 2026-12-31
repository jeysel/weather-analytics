package handlers

import (
	"context"
	"sort"
	"sync"
	"time"

	"cloud.google.com/go/civil"
)

// Constantes compartilhadas de comparação histórica (specs 041 e 044).
const (
	minCoverageRatio = 0.90
	minHistoryYears  = 3
	maxHistoryYears  = 10
)

// DrySpellResult representa o resultado da contagem de dias consecutivos sem chuva (< 1 mm).
type DrySpellResult struct {
	Dias            int      `json:"dias"`
	Minimo          bool     `json:"minimo"`
	UltimaChuvaData *string  `json:"ultima_chuva_data"`
	UltimaChuvaMM   *float64 `json:"ultima_chuva_mm"`
}

// ComputeDrySpell conta dias consecutivos com precipitação < 1,0 mm a partir de anchor para trás.
// Regras (spec 044):
//   - Se encontrar um dia sem dado (ausente ou nulo) antes de achar chuva >= 1 mm, para e marca Minimo = true.
//   - Se anchor já teve chuva >= 1 mm, retorna Dias = 0, Minimo = false com anchor como ultima_chuva.
//   - Se toda a série desde earliestDate for < 1 mm sem lacunas, retorna Minimo = false e UltimaChuvaData = nil.
func ComputeDrySpell(anchor civil.Date, earliestDate *civil.Date, precipByDate map[civil.Date]*float64) DrySpellResult {
	if len(precipByDate) == 0 {
		return DrySpellResult{Dias: 0, Minimo: true}
	}

	earliest := anchor
	if earliestDate != nil {
		earliest = *earliestDate
	} else {
		for d := range precipByDate {
			if d.Before(earliest) {
				earliest = d
			}
		}
	}

	dias := 0
	for cur := anchor; !cur.Before(earliest); cur = cur.AddDays(-1) {
		val, ok := precipByDate[cur]
		if !ok || val == nil {
			// Lacuna encontrada antes de registrar chuva: contagem é limite inferior.
			return DrySpellResult{
				Dias:   dias,
				Minimo: true,
			}
		}
		if *val >= rainDayThresholdMM {
			ds := cur.String()
			mm := round1(*val)
			return DrySpellResult{
				Dias:            dias,
				Minimo:          false,
				UltimaChuvaData: &ds,
				UltimaChuvaMM:   &mm,
			}
		}
		dias++
	}

	// Toda a série disponível ficou abaixo de 1 mm, sem lacuna interna.
	return DrySpellResult{
		Dias:   dias,
		Minimo: false,
	}
}

// DrySpellSummary representa o resumo agregado em SQL por município (1 linha/município)
// para montar o mesmo DrySpellResult de ComputeDrySpell sem carregar 295 × 365 linhas em Go.
type DrySpellSummary struct {
	FirstDate       *civil.Date
	UltimaChuvaData *civil.Date
	UltimaChuvaMM   *float64
	UltimaFaltaData *civil.Date
}

// BuildDrySpellFromSummary converte o resumo agregado no SQL em DrySpellResult,
// preservando exatamente as regras de ComputeDrySpell:
//   - Sem nenhum registro (FirstDate == nil): Dias = 0, Minimo = true.
//   - Se houver dia ausente ou precipitação nula (UltimaFaltaData) mais recente que
//     UltimaChuvaData (ou sem chuva na janela), a contagem para nessa lacuna (Minimo = true).
//   - Caso contrário, se houver UltimaChuvaData, Dias = anchor - UltimaChuvaData e Minimo = false.
//   - Se não houver chuva nem lacuna na janela [FirstDate, anchor], Dias = anchor - FirstDate + 1 e Minimo = false.
func BuildDrySpellFromSummary(anchor civil.Date, s DrySpellSummary) DrySpellResult {
	if s.FirstDate == nil {
		return DrySpellResult{Dias: 0, Minimo: true}
	}

	if s.UltimaFaltaData != nil {
		if s.UltimaChuvaData == nil || s.UltimaFaltaData.After(*s.UltimaChuvaData) {
			dias := int(anchor.DaysSince(*s.UltimaFaltaData))
			if dias < 0 {
				dias = 0
			}
			return DrySpellResult{
				Dias:   dias,
				Minimo: true,
			}
		}
	}

	if s.UltimaChuvaData != nil {
		dias := int(anchor.DaysSince(*s.UltimaChuvaData))
		if dias < 0 {
			dias = 0
		}
		ds := s.UltimaChuvaData.String()
		var mm *float64
		if s.UltimaChuvaMM != nil {
			v := round1(*s.UltimaChuvaMM)
			mm = &v
		}
		return DrySpellResult{
			Dias:            dias,
			Minimo:          false,
			UltimaChuvaData: &ds,
			UltimaChuvaMM:   mm,
		}
	}

	dias := int(anchor.DaysSince(*s.FirstDate)) + 1
	if dias < 0 {
		dias = 0
	}
	return DrySpellResult{
		Dias:   dias,
		Minimo: false,
	}
}

// HistYearSample guarda o valor agregado e a quantidade de dias presentes de um ano anterior.
type HistYearSample struct {
	Year         int
	DaysWithData int
	Value        *float64
}

// ComputeHistoricalTypical aplica a regra única de comparação histórica (specs 041 e 044):
//   - O período atual precisa ter >= 90% dos dias esperados; caso contrário completo = false e tipico = nil.
//   - Cada ano anterior só entra se tiver >= 90% dos dias esperados e valor não nulo.
//   - São necessários no mínimo 3 anos válidos; caso contrário tipico = nil.
func ComputeHistoricalTypical(currentDays, expectedDays int, samples []HistYearSample) (tipico *float64, anos []int, completo bool) {
	if expectedDays <= 0 {
		return nil, []int{}, false
	}
	completo = float64(currentDays)/float64(expectedDays) >= minCoverageRatio
	if !completo {
		return nil, []int{}, false
	}

	var sum float64
	validYears := make([]int, 0, len(samples))
	for _, s := range samples {
		if s.Value == nil {
			continue
		}
		if float64(s.DaysWithData)/float64(expectedDays) >= minCoverageRatio {
			sum += *s.Value
			validYears = append(validYears, s.Year)
		}
	}
	sort.Ints(validYears)
	if len(validYears) < minHistoryYears {
		return nil, validYears, true
	}
	avg := round1(sum / float64(len(validYears)))
	return &avg, validYears, true
}

// MesAteAgoraBounds determina o intervalo do "mês até agora" ancorado no dia fechado.
// Quando o relógio está no dia 1º de um mês, o último dia fechado (anchor) é o último dia do mês anterior,
// resultando automaticamente no mês anterior completo.
func MesAteAgoraBounds(anchor civil.Date) (inicio, fim civil.Date, yearMonth string, mesCompleto bool) {
	inicio = civil.Date{Year: anchor.Year, Month: anchor.Month, Day: 1}
	fim = anchor
	yearMonth = anchor.String()[:7]
	nextDay := anchor.AddDays(1)
	mesCompleto = nextDay.Month != anchor.Month
	return inicio, fim, yearMonth, mesCompleto
}

// ShiftDateYears recua k anos preservando 29/02 -> 28/02 em anos não bissextos.
func ShiftDateYears(d civil.Date, yearsBack int) civil.Date {
	y := d.Year - yearsBack
	day := d.Day
	if d.Month == time.February && day == 29 && !isLeapYear(y) {
		day = 28
	}
	return civil.Date{Year: y, Month: d.Month, Day: day}
}

func isLeapYear(y int) bool {
	return (y%4 == 0 && y%100 != 0) || (y%400 == 0)
}

type cacheFlight[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// anchorCache guarda valores em memória indexados pela âncora (dia fechado + última
// coleta, ver cacheAnchor) + subchave,
// com coalescing (singleflight) para agrupar pedidos simultâneos na mesma chave.
// O valor só é gravado após o sucesso do cálculo. Quando a âncora muda, todo o mapa anterior é descartado automaticamente.
type anchorCache[T any] struct {
	mu       sync.Mutex
	limit    int // máximo de entradas por âncora; 0 = sem limite
	anchor   string
	items    map[string]T
	inFlight map[string]*cacheFlight[T]
}

func (c *anchorCache[T]) Get(anchor, key string) (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.anchor != anchor || c.items == nil {
		var zero T
		return zero, false
	}
	v, ok := c.items[key]
	return v, ok
}

func (c *anchorCache[T]) Set(anchor, key string, val T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.anchor != anchor || c.items == nil {
		c.anchor = anchor
		c.items = make(map[string]T)
		c.inFlight = make(map[string]*cacheFlight[T])
	}
	c.store(key, val)
}

// store grava o valor respeitando o limite de entradas; exige c.mu travado.
func (c *anchorCache[T]) store(key string, val T) {
	if _, exists := c.items[key]; !exists && c.limit > 0 && len(c.items) >= c.limit {
		for old := range c.items {
			delete(c.items, old)
			break
		}
	}
	c.items[key] = val
}

// Do devolve o valor em cache ou agrupa chamadas simultâneas para (anchor, key)
// em uma única execução de fn.
func (c *anchorCache[T]) Do(ctx context.Context, anchor, key string, fn func() (T, error)) (T, error) {
	c.mu.Lock()
	if c.anchor != anchor {
		c.anchor = anchor
		c.items = make(map[string]T)
		c.inFlight = make(map[string]*cacheFlight[T])
	}
	if v, ok := c.items[key]; ok {
		c.mu.Unlock()
		return v, nil
	}
	if fl, ok := c.inFlight[key]; ok {
		c.mu.Unlock()
		select {
		case <-fl.done:
			return fl.val, fl.err
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
	}
	fl := &cacheFlight[T]{done: make(chan struct{})}
	if c.inFlight == nil {
		c.inFlight = make(map[string]*cacheFlight[T])
	}
	c.inFlight[key] = fl
	c.mu.Unlock()

	val, err := fn()
	fl.val = val
	fl.err = err

	c.mu.Lock()
	if c.anchor == anchor {
		if err == nil {
			if c.items == nil {
				c.items = make(map[string]T)
			}
			c.store(key, val)
		}
		delete(c.inFlight, key)
	}
	close(fl.done)
	c.mu.Unlock()

	return val, err
}
