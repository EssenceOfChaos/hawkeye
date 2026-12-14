package imports

import (
	"slices"

	"hawkeye/internal/validation"
)

// Answers are a person's answers to a preview's questions: question ID to option value.
type Answers map[string]string

// CheckAnswers refuses answers that don't fit the preview: a question left unanswered, an answer to a question that doesn't exist, or a value
// that isn't one of the question's options. Nothing is ever defaulted: whoever applies must have asked every question.
func CheckAnswers(p Preview, a Answers) error {
	bad := map[string]string{}
	asked := map[string]bool{}
	for _, q := range p.Questions {
		asked[q.ID] = true
		v, ok := a[q.ID]
		if !ok {
			bad["answers."+q.ID] = "is required"
			continue
		}
		if !slices.ContainsFunc(q.Options, func(o Option) bool { return o.Value == v }) {
			bad["answers."+q.ID] = "must be one of the question's options"
		}
	}
	for id := range a {
		if !asked[id] {
			bad["answers."+id] = "is not a question in this preview"
		}
	}
	if len(bad) > 0 {
		return &validation.Error{Fields: bad}
	}
	return nil
}
