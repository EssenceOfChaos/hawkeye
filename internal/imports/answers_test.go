package imports

import (
	"errors"
	"testing"

	"hawkeye/internal/validation"
)

func TestCheckAnswers(t *testing.T) {
	p := gapPreview()
	if err := CheckAnswers(p, Answers{"q1": OptionMove, "q2": OptionSkip}); err != nil {
		t.Fatalf("all answered: %v", err)
	}
	err := CheckAnswers(p, Answers{"q1": "upgrade", "q9": OptionMove})
	var ve *validation.Error
	if !errors.As(err, &ve) {
		t.Fatalf("want a validation error, got %v", err)
	}
	for _, f := range []string{"answers.q1", "answers.q2", "answers.q9"} {
		if _, ok := ve.Fields[f]; !ok {
			t.Errorf("no error for %s: %v", f, ve.Fields)
		}
	}
	if len(ve.Fields) != 3 {
		t.Errorf("fields: %v", ve.Fields)
	}
}
