package draft_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/draft"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

func TestDraft(t *testing.T) {
	c := func(sel, text string) compare.Candidate { return compare.Candidate{Selector: sel, Text: text} }
	tests := []struct {
		name       string
		app, proto []compare.Candidate
		want       []manifest.Element
	}{
		{
			"pairs matching text, named from the component",
			[]compare.Candidate{c(`[data-component="Rail"]`, "Home"), c(`[data-component="Card"]`, "Hi")},
			[]compare.Candidate{c(".rail", "Home"), c(".card", "Hi"), c(".other", "Zed")},
			[]manifest.Element{
				{Name: "Card", Prototype: ".card", App: `[data-component="Card"]`},
				{Name: "Rail", Prototype: ".rail", App: `[data-component="Rail"]`},
			},
		},
		{
			"ambiguous on the app side",
			[]compare.Candidate{c(`[data-component="A"]`, "x"), c(`[data-component="B"]`, "x")},
			[]compare.Candidate{c(".a", "x")},
			nil,
		},
		{
			"ambiguous on the prototype side",
			[]compare.Candidate{c(`[data-component="A"]`, "x")},
			[]compare.Candidate{c(".a", "x"), c(".b", "x")},
			nil,
		},
		{
			"empty text",
			[]compare.Candidate{c(`[data-component="A"]`, "")},
			[]compare.Candidate{c(".a", "")},
			nil,
		},
		{
			"component repeated with different text keeps the first name only",
			[]compare.Candidate{c(`[data-component="A"]`, "x"), c(`[data-component="A"]`, "y")},
			[]compare.Candidate{c(".a", "x"), c(".b", "y")},
			[]manifest.Element{{Name: "A", Prototype: ".a", App: `[data-component="A"]`}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := draft.Draft(tt.app, tt.proto)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Draft (-want +got):\n%s", diff)
			}
		})
	}
}
