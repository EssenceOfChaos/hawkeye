package imports_test

import (
	"errors"
	"testing"

	"hawkeye/internal/imports"
	"hawkeye/internal/validation"
)

func TestCheckLeaveRefusesWhatIsNotAnItem(t *testing.T) {
	p := imports.Preview{Items: []imports.Item{{Ref: "ur:monitor:1", Name: "Shop"}, {Ref: "ur:monitor:2", Name: "Blog"}}}
	if err := imports.CheckLeave(p, []string{"ur:monitor:2"}); err != nil {
		t.Errorf("a real item: %v", err)
	}
	if err := imports.CheckLeave(p, nil); err != nil {
		t.Errorf("nothing left out: %v", err)
	}
	var ve *validation.Error
	if err := imports.CheckLeave(p, []string{"ur:monitor:1", "Shop"}); !errors.As(err, &ve) || ve.Fields["leave.Shop"] == "" || len(ve.Fields) != 1 {
		t.Errorf("a name instead of a ref: %v", err)
	}
}
