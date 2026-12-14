package imports_test

import (
	"encoding/json"
	"strings"
	"testing"

	"hawkeye/internal/imports"
)

func TestResultForReadingDropsSecrets(t *testing.T) {
	r := imports.Result{
		Created: []imports.ResultItem{{Ref: "ur:monitor:1", Kind: imports.KindMonitor, Name: "Shop"},
			{Ref: "ur:integration:5", Kind: imports.KindDestination, Name: "Deploy hook"}},
		ToDo:           []string{"Shop: point the job somewhere"},
		WebhookSecrets: map[string]string{"ur:integration:5": "whsec-test"},
	}
	got := r.ForReading()
	raw, _ := json.Marshal(got)
	if got.WebhookSecrets != nil || strings.Contains(string(raw), "whsec-test") {
		t.Errorf("secrets kept: %s", raw)
	}
	if len(got.ToDo) != 2 || !strings.HasPrefix(got.ToDo[1], "Deploy hook: ") || !strings.Contains(got.ToDo[1], "add it again") {
		t.Errorf("to do: %q", got.ToDo)
	}
	if r.WebhookSecrets["ur:integration:5"] != "whsec-test" || len(r.ToDo) != 1 {
		t.Errorf("the original changed: %+v", r)
	}
}
