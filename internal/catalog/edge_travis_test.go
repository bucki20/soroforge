package catalog

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDiffEdgeCases(t *testing.T) {
	base := Interface{
		Functions: []Function{fn("increment", "u32")},
		Events:    []Event{{Name: "incremented", Params: []Param{p("by", "u32")}}},
	}

	tests := []struct {
		name string
		from Interface
		to   Interface
		want []Change
	}{
		{
			name: "both empty",
			from: Interface{},
			to:   Interface{},
			want: nil,
		},
		{
			name: "removing a function is breaking",
			from: base,
			to:   Interface{Events: base.Events},
			want: []Change{{Kind: Removed, Item: "fn", Name: "increment", Signature: "fn increment() -> u32", Breaking: true}},
		},
		{
			name: "adding an event is not breaking",
			from: Interface{},
			to:   Interface{Events: []Event{{Name: "created", Params: []Param{p("id", "u64")}}}},
			want: []Change{{Kind: Added, Item: "event", Name: "created", Signature: "event created(id: u64)"}},
		},
		{
			name: "changing an event is not breaking",
			from: base,
			to: Interface{
				Functions: base.Functions,
				Events:    []Event{{Name: "incremented", Params: []Param{p("by", "i32")}}},
			},
			want: []Change{{
				Kind: Changed, Item: "event", Name: "incremented",
				Signature: "event incremented(by: i32)", Previous: "event incremented(by: u32)", Breaking: false,
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Diff(tt.from, tt.to))
		})
	}
}

func TestHasBreakingEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		changes []Change
		want    bool
	}{
		{name: "nil changes", changes: nil, want: false},
		{name: "empty changes", changes: []Change{}, want: false},
		{
			name:    "only non-breaking changes",
			changes: []Change{{Kind: Added, Item: "fn", Name: "reset", Breaking: false}, {Kind: Changed, Item: "event", Name: "bumped", Breaking: false}},
			want:    false,
		},
		{
			name:    "one breaking change",
			changes: []Change{{Kind: Removed, Item: "fn", Name: "get", Breaking: true}},
			want:    true,
		},
		{
			name:    "mixed changes",
			changes: []Change{{Kind: Added, Item: "fn", Name: "reset"}, {Kind: Removed, Item: "fn", Name: "get", Breaking: true}},
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, HasBreaking(tt.changes))
		})
	}
}
