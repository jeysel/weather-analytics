package labels

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func parseTSRecord(t *testing.T, source, constName string) map[string]string {
	t.Helper()
	blockRe := regexp.MustCompile(`(?s)export const ` + regexp.QuoteMeta(constName) + `\b[^=]*=\s*\{(.*?)\};`)
	m := blockRe.FindStringSubmatch(source)
	if m == nil {
		t.Fatalf("%s não encontrado em web/src/labels.ts", constName)
	}
	pairRe := regexp.MustCompile(`["']?([A-Za-z_][A-Za-z0-9_]*)["']?\s*:\s*"([^"]*)"`)
	matches := pairRe.FindAllStringSubmatch(m[1], -1)
	out := make(map[string]string, len(matches))
	for _, pair := range matches {
		out[pair[1]] = pair[2]
	}
	return out
}

func TestTranslationDictsMatchWebLabelsTS(t *testing.T) {
	labelsTSPath := filepath.Join("..", "..", "..", "web", "src", "labels.ts")
	raw, err := os.ReadFile(labelsTSPath)
	if err != nil {
		t.Fatalf("erro lendo %s: %v", labelsTSPath, err)
	}
	src := string(raw)

	cases := []struct {
		name   string
		goDict map[string]string
	}{
		{"ALERT_TYPE_PT", AlertTypePT},
		{"SEVERITY_PT", SeverityPT},
		{"CLASS_LABELS_PT", ClassLabelsPT},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tsDict := parseTSRecord(t, src, tc.name)
			if !reflect.DeepEqual(tsDict, tc.goDict) {
				t.Fatalf("divergência entre web/src/labels.ts (%s) e Go:\nTS: %#v\nGo: %#v", tc.name, tsDict, tc.goDict)
			}
		})
	}
}

// parseAcceptedValues extrai os valores de `accepted_values` de uma coluna em mart_climate.yml.
func parseAcceptedValues(t *testing.T, yml, columnName string) []string {
	t.Helper()
	lines := strings.Split(yml, "\n")
	inCol := false
	inAccepted := false
	var values []string

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "- name:") {
			name := strings.TrimSpace(strings.TrimPrefix(trimmed, "- name:"))
			if name == columnName {
				inCol = true
				inAccepted = false
				continue
			}
			if inCol {
				break
			}
		}
		if !inCol {
			continue
		}
		if strings.HasPrefix(trimmed, "- accepted_values:") {
			inAccepted = true
			continue
		}
		if !inAccepted {
			continue
		}
		if strings.HasPrefix(trimmed, "values:") {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "values:"))
			if strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]") {
				inner := strings.TrimSuffix(strings.TrimPrefix(rest, "["), "]")
				for _, item := range strings.Split(inner, ",") {
					v := strings.Trim(strings.TrimSpace(item), `"'`)
					if v != "" {
						values = append(values, v)
					}
				}
				break
			}
			continue
		}
		if strings.HasPrefix(trimmed, "- ") {
			v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), `"'`)
			if v != "" {
				values = append(values, v)
			}
		} else if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			break
		}
	}
	if len(values) == 0 {
		t.Fatalf("accepted_values não encontrado para coluna %q em mart_climate.yml", columnName)
	}
	return values
}

func TestAllMartClimateAcceptedValuesTranslated(t *testing.T) {
	ymlPath := filepath.Join("..", "..", "..", "dbt", "models", "marts", "schema", "mart_climate.yml")
	raw, err := os.ReadFile(ymlPath)
	if err != nil {
		t.Fatalf("erro lendo %s: %v", ymlPath, err)
	}
	yml := string(raw)

	checks := []struct {
		column string
		dict   map[string]string
	}{
		{"alert_type", AlertTypePT},
		{"severity", SeverityPT},
		{"precipitation_class", ClassLabelsPT},
	}

	for _, c := range checks {
		t.Run(c.column, func(t *testing.T) {
			vals := parseAcceptedValues(t, yml, c.column)
			for _, v := range vals {
				tr, ok := c.dict[v]
				if !ok || strings.TrimSpace(tr) == "" {
					t.Errorf("valor %q da coluna %s em mart_climate.yml sem tradução em labels.go", v, c.column)
				}
			}
		})
	}
}
