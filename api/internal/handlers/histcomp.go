package handlers

import (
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

// anchorCache guarda valores em memória indexados pela data-âncora + subchave.
// Quando a data-âncora muda, todo o mapa anterior é descartado automaticamente.
type anchorCache[T any] struct {
	mu     sync.RWMutex
	anchor string
	items  map[string]T
}

func (c *anchorCache[T]) Get(anchor, key string) (T, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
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
	}
	c.items[key] = val
}
