package sort

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/protocolbuffers/txtpbfmt/ast"
	"github.com/protocolbuffers/txtpbfmt/config"
)

func TestParseSubfieldSpec(t *testing.T) {
	tests := []struct {
		name             string
		subfieldSpec     string
		wantField        string
		wantSubfieldPath []string
	}{{
		name:             "empty",
		subfieldSpec:     "",
		wantField:        "",
		wantSubfieldPath: []string{""},
	}, {
		name:             "no dot",
		subfieldSpec:     "subfield",
		wantField:        "",
		wantSubfieldPath: []string{"subfield"},
	}, {
		name:             "one dot",
		subfieldSpec:     "field.subfield",
		wantField:        "field",
		wantSubfieldPath: []string{"subfield"},
	}, {
		name:             "multiple dots",
		subfieldSpec:     "field.subfield1.subfield2",
		wantField:        "field",
		wantSubfieldPath: []string{"subfield1", "subfield2"},
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotField, gotSubfieldPath := parseSubfieldSpec(tc.subfieldSpec)
			if gotField != tc.wantField {
				t.Errorf("parseSubfieldSpec(%q) got field %q, want %q", tc.subfieldSpec, gotField, tc.wantField)
			}
			if diff := cmp.Diff(tc.wantSubfieldPath, gotSubfieldPath); diff != "" {
				t.Errorf("parseSubfieldSpec(%q) returned diff (-want +got):\n%s", tc.subfieldSpec, diff)
			}
		})
	}
}

func TestProcess(t *testing.T) {
	tests := []struct {
		name               string
		nodes              []*ast.Node
		c                  config.Config
		want               []*ast.Node
		wantErr            string
		skipSortFunction   bool
		skipFilterFunction bool
		skipValuesFunction bool
	}{{
		name:  "empty nodes",
		nodes: []*ast.Node{},
		c:     config.Config{},
		want:  []*ast.Node{},
	}, {
		name: "filter function",
		nodes: []*ast.Node{
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
			},
			{
				Name: "b",
				Values: []*ast.Value{
					{Value: "2"},
				},
			},
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
			},
		},
		c: config.Config{
			RemoveDuplicateValuesForRepeatedFields: true,
		},
		want: []*ast.Node{
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
			},
			{
				Name: "b",
				Values: []*ast.Value{
					{Value: "2"},
				},
			},
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
				Deleted: true,
			},
		},
	}, {
		name: "sort function",
		nodes: []*ast.Node{
			{Name: "b"},
			{Name: "a"},
		},
		c: config.Config{
			SortFieldsByFieldName: true,
		},
		want: []*ast.Node{
			{Name: "a"},
			{Name: "b"},
		},
	}, {
		name: "values function",
		nodes: []*ast.Node{
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "2"},
					{Value: "1"},
				},
				ValuesAsList: true,
			},
		},
		c: config.Config{
			SortRepeatedFieldsByContent: true,
		},
		want: []*ast.Node{
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
					{Value: "2"},
				},
				ValuesAsList: true,
			},
		},
	}, {
		name: "use short repeated primitive fields",
		nodes: []*ast.Node{
			{Name: "foo", Values: []*ast.Value{{Value: "1"}}},
			{Name: "foo", Values: []*ast.Value{{Value: "2"}}},
			{Name: "bar", Values: []*ast.Value{{Value: "3"}}},
		},
		c: config.Config{
			UseShortRepeatedPrimitiveFields: true,
		},
		want: []*ast.Node{
			{Name: "foo", Values: []*ast.Value{{Value: "1"}, {Value: "2"}}, ValuesAsList: true, ChildrenSameLine: true},
			{Name: "foo", Values: []*ast.Value{{Value: "2"}}, Deleted: true},
			{Name: "bar", Values: []*ast.Value{{Value: "3"}}},
		},
	}, {
		name: "use short repeated primitive fields with single element list (ValuesAsList: true)",
		nodes: []*ast.Node{
			{Name: "foo", Values: []*ast.Value{{Value: "1"}}, ValuesAsList: true},
		},
		c: config.Config{
			UseShortRepeatedPrimitiveFields: true,
		},
		want: []*ast.Node{
			{Name: "foo", Values: []*ast.Value{{Value: "1"}}, ValuesAsList: true},
		},
	}, {
		name: "use short repeated primitive fields with single element list (ValuesAsList: false)",
		nodes: []*ast.Node{
			{Name: "foo", Values: []*ast.Value{{Value: "1"}}},
		},
		c: config.Config{
			UseShortRepeatedPrimitiveFields: true,
		},
		want: []*ast.Node{
			{Name: "foo", Values: []*ast.Value{{Value: "1"}}},
		},
	}, {
		name: "error in sort function",
		nodes: []*ast.Node{
			{Name: "a"},
			{Name: "b"},
		},
		c: config.Config{
			SortFieldsByFieldName: true,
			FieldSortOrder: map[string][]string{
				config.RootName: []string{},
			},
			RequireFieldSortOrderToMatchAllFieldsInNode: true,
		},
		want: []*ast.Node{
			{Name: "a"},
			{Name: "b"},
		},
		wantErr: "fields parsed that were not specified",
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sortFunction := nodeSortFunctionConfig(tc.c)
			if tc.skipSortFunction {
				sortFunction = nil
			}
			filterFunction := nodeFilterFunctionConfig(tc.c)
			if tc.skipFilterFunction {
				filterFunction = nil
			}
			valuesFunction := valuesSortFunctionConfig(tc.c)
			if tc.skipValuesFunction {
				valuesFunction = nil
			}
			err := process(nil, tc.nodes, sortFunction, filterFunction, valuesFunction, tc.c)
			if tc.wantErr != "" {
				if err == nil {
					t.Errorf("process(%v, %v, %v, %v) got nil error, want %q", tc.nodes, sortFunction, filterFunction, valuesFunction, tc.wantErr)
				} else if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("process(%v, %v, %v, %v) got error %q, want %q", tc.nodes, sortFunction, filterFunction, valuesFunction, err.Error(), tc.wantErr)
				}
			} else if err != nil {
				t.Errorf("process(%v, %v, %v, %v) got error %v, want nil", tc.nodes, sortFunction, filterFunction, valuesFunction, err)
			}

			if diff := cmp.Diff(tc.want, tc.nodes); diff != "" {
				t.Errorf("process(%v, %v, %v, %v) returned diff (-want +got):\n%s", tc.nodes, sortFunction, filterFunction, valuesFunction, diff)
			}
		})
	}
}

func TestRemoveDuplicates(t *testing.T) {
	tests := []struct {
		name  string
		nodes []*ast.Node
		want  []*ast.Node
	}{{
		name:  "empty nodes",
		nodes: []*ast.Node{},
		want:  []*ast.Node{},
	}, {
		name: "no duplicates",
		nodes: []*ast.Node{
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
			},
			{
				Name: "b",
				Values: []*ast.Value{
					{Value: "2"},
				},
			},
		},
		want: []*ast.Node{
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
			},
			{
				Name: "b",
				Values: []*ast.Value{
					{Value: "2"},
				},
			},
		},
	}, {
		name: "duplicates",
		nodes: []*ast.Node{
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
			},
			{
				Name: "b",
				Values: []*ast.Value{
					{Value: "2"},
				},
			},
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
			},
		},
		want: []*ast.Node{
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
			},
			{
				Name: "b",
				Values: []*ast.Value{
					{Value: "2"},
				},
			},
			{
				Name: "a",
				Values: []*ast.Value{
					{Value: "1"},
				},
				Deleted: true,
			},
		},
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			removeDuplicates(tc.nodes)
			if diff := cmp.Diff(tc.want, tc.nodes); diff != "" {
				t.Errorf("removeDuplicates(%v) returned diff (-want +got):\n%s", tc.nodes, diff)
			}
		})
	}
}

func TestNodeSortFunction(t *testing.T) {
	tests := []struct {
		name string
		c    config.Config
		want bool
	}{{
		name: "empty config",
		c:    config.Config{},
		want: false,
	}, {
		name: "SortFieldsByFieldName",
		c:    config.Config{SortFieldsByFieldName: true},
		want: true,
	}, {
		name: "SortRepeatedFieldsByContent",
		c:    config.Config{SortRepeatedFieldsByContent: true},
		want: true,
	}, {
		name: "SortRepeatedFieldsBySubfield",
		c:    config.Config{SortRepeatedFieldsBySubfield: []string{"field.subfield"}},
		want: true,
	}, {
		name: "SortRepeatedFieldsBySubfieldInDNSOrder",
		c:    config.Config{SortRepeatedFieldsBySubfield: []string{"field.subfield"}, DNSSortOrder: true},
		want: true,
	}, {
		name: "FieldSortOrder",
		c: config.Config{
			FieldSortOrder: map[string][]string{
				"parent": []string{"child"},
			},
		},
		want: true,
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := nodeSortFunctionConfig(tc.c)
			if (got != nil) != tc.want {
				t.Errorf("nodeSortFunctionConfig(%v) got %v, want %v", tc.c, got, tc.want)
			}
		})
	}
}

func TestNodeFilterFunction(t *testing.T) {
	tests := []struct {
		name string
		c    config.Config
		want bool
	}{{
		name: "empty config",
		c:    config.Config{},
		want: false,
	}, {
		name: "RemoveDuplicateValuesForRepeatedFields",
		c:    config.Config{RemoveDuplicateValuesForRepeatedFields: true},
		want: true,
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := nodeFilterFunctionConfig(tc.c)
			if (got != nil) != tc.want {
				t.Errorf("nodeFilterFunctionConfig(%v) got %v, want %v", tc.c, got, tc.want)
			}
		})
	}
}

func TestValuesSortFunction(t *testing.T) {
	tests := []struct {
		name string
		c    config.Config
		want bool
	}{{
		name: "empty config",
		c:    config.Config{},
		want: false,
	}, {
		name: "SortRepeatedFieldsByContent",
		c:    config.Config{SortRepeatedFieldsByContent: true},
		want: true,
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := valuesSortFunctionConfig(tc.c)
			if (got != nil) != tc.want {
				t.Errorf("valuesSortFunctionConfig(%v) got %v, want %v", tc.c, got, tc.want)
			}
		})
	}
}

func TestFieldOrderPriority(t *testing.T) {
	tests := []struct {
		name         string
		parentName   string
		node         *ast.Node
		priorities   map[string]int
		useCollector bool
		want         int
		wantUnsorted []unsortedField
	}{{
		name:         "comment_only",
		parentName:   "parent",
		node:         &ast.Node{Name: ""},
		priorities:   map[string]int{"child": 1},
		useCollector: true,
		want:         math.MaxInt,
	}, {
		name:         "in_priorities",
		parentName:   "parent",
		node:         &ast.Node{Name: "child"},
		priorities:   map[string]int{"child": 2},
		useCollector: true,
		want:         2,
	}, {
		name:         "not_in_priorities_with_collector",
		parentName:   "parent",
		node:         &ast.Node{Name: "child", Start: ast.Position{Line: 7}},
		priorities:   map[string]int{"other": 1},
		useCollector: true,
		want:         0,
		wantUnsorted: []unsortedField{{FieldName: "child", Line: 7, ParentFieldName: "parent"}},
	}, {
		name:         "not_in_priorities_nil_collector",
		parentName:   "parent",
		node:         &ast.Node{Name: "child", Start: ast.Position{Line: 7}},
		priorities:   map[string]int{"other": 1},
		useCollector: false,
		want:         0,
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotUnsorted []unsortedField
			var collector unsortedFieldCollectorFunc
			if tc.useCollector {
				collector = func(name string, line int32, parent string) {
					gotUnsorted = append(gotUnsorted, unsortedField{
						FieldName:       name,
						Line:            line,
						ParentFieldName: parent,
					})
				}
			}
			got := fieldOrderPriority(tc.parentName, tc.node, tc.priorities, collector)
			if got != tc.want {
				t.Errorf("fieldOrderPriority(%q, %v, %v, useCollector=%t) = %d, want %d", tc.parentName, tc.node, tc.priorities, tc.useCollector, got, tc.want)
			}
			if diff := cmp.Diff(tc.wantUnsorted, gotUnsorted); diff != "" {
				t.Errorf("fieldOrderPriority(%q, %v, %v, useCollector=%t) unsorted fields diff (-want +got):\n%s", tc.parentName, tc.node, tc.priorities, tc.useCollector, diff)
			}
		})
	}
}

func node(name string, children ...*ast.Node) *ast.Node {
	return &ast.Node{Name: name, Children: children}
}

func valueNode(name, val string) *ast.Node {
	return &ast.Node{Name: name, Values: []*ast.Value{{Value: val}}}
}

func TestByFieldOrders(t *testing.T) {
	order := map[string][]string{"parent": {"b", "a"}}
	rootOrder := map[string][]string{config.RootName: {"b", "a"}}
	dupOrder := map[string][]string{"parent": {"a", "b", "a"}}
	unknown := &ast.Node{Name: "unknown", Start: ast.Position{Line: 2}}
	wantRootUnknown := map[unsortedField]bool{{FieldName: "unknown", Line: 2, ParentFieldName: config.RootName}: true}
	tests := []struct {
		name         string
		orders       map[string][]string
		parent       *ast.Node
		ni, nj       *ast.Node
		isWholeSlice bool
		wantLess     bool
		wantUnsorted map[unsortedField]bool
	}{
		{name: "parent_mismatch", orders: order, parent: node("other"), ni: node("b"), nj: node("a"), isWholeSlice: true},
		{name: "root_mismatch", orders: order, ni: node("b"), nj: node("a"), isWholeSlice: true},
		{name: "not_whole_slice", orders: order, parent: node("parent"), ni: node("b"), nj: node("a"), isWholeSlice: false},
		{name: "parent_match", orders: order, parent: node("parent"), ni: node("b"), nj: node("a"), isWholeSlice: true, wantLess: true},
		{name: "root_match", orders: rootOrder, ni: node("b"), nj: node("a"), isWholeSlice: true, wantLess: true},
		{name: "root_unknown_reports_root_name", orders: rootOrder, ni: unknown, nj: node("b"), isWholeSlice: true, wantLess: true, wantUnsorted: wantRootUnknown},
		{name: "duplicate_field_last_wins", orders: dupOrder, parent: node("parent"), ni: node("b"), nj: node("a"), isWholeSlice: true, wantLess: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var collected map[unsortedField]bool
			less := byFieldOrders(tc.orders, func(name string, line int32, parent string) {
				if collected == nil {
					collected = make(map[unsortedField]bool)
				}
				collected[unsortedField{FieldName: name, Line: line, ParentFieldName: parent}] = true
			})
			if got := less(tc.parent, tc.ni, tc.nj, tc.isWholeSlice); got != tc.wantLess {
				t.Errorf("byFieldOrders(%v)(%v, %v, %v, %t) = %t, want %t", tc.orders, tc.parent, tc.ni, tc.nj, tc.isWholeSlice, got, tc.wantLess)
			}
			if got := less(tc.parent, tc.nj, tc.ni, tc.isWholeSlice); got {
				t.Errorf("byFieldOrders(%v)(%v, %v, %v, %t) = %t, want false", tc.orders, tc.parent, tc.nj, tc.ni, tc.isWholeSlice, got)
			}
			if diff := cmp.Diff(tc.wantUnsorted, collected); diff != "" {
				t.Errorf("byFieldOrders(%v) unsorted fields diff (-want +got):\n%s", tc.orders, diff)
			}
		})
	}
}

func TestChainNodeLessNil(t *testing.T) {
	tests := []struct {
		name        string
		comparators []ast.NodeLess
	}{
		{name: "nil_slice"},
		{name: "empty_slice", comparators: []ast.NodeLess{}},
		{name: "only_nils", comparators: []ast.NodeLess{nil, nil}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := chainNodeLess(tc.comparators); got != nil {
				t.Errorf("chainNodeLess(%s) = non-nil, want nil", tc.name)
			}
		})
	}
}

func TestChainNodeLess(t *testing.T) {
	byLen := func(_, a, b *ast.Node, _ bool) bool { return len(a.Name) < len(b.Name) }
	byFirst := func(_, a, b *ast.Node, _ bool) bool { return a.Name[0] < b.Name[0] }
	byLast := func(_, a, b *ast.Node, _ bool) bool { return a.Name[len(a.Name)-1] < b.Name[len(b.Name)-1] }
	sortNames := func(names []string, less ast.NodeLess, opts ...ast.SortOption) []string {
		ns := make([]*ast.Node, len(names))
		for i, n := range names {
			ns[i] = node(n)
		}
		ast.SortNodes(nil, ns, less, opts...)
		got := make([]string, len(ns))
		for i, n := range ns {
			got[i] = n.Name
		}
		return got
	}
	input := []string{"a2", "c", "b2", "a1"}
	tests := []struct {
		name        string
		comparators []ast.NodeLess
		reverse     bool
		want        []string
	}{
		{name: "one", comparators: []ast.NodeLess{ast.ByFieldName}, want: []string{"a1", "a2", "b2", "c"}},
		{name: "one_with_nils", comparators: []ast.NodeLess{nil, ast.ByFieldName, nil}, want: []string{"a1", "a2", "b2", "c"}},
		{name: "two", comparators: []ast.NodeLess{byLen, byFirst}, want: []string{"c", "a2", "a1", "b2"}},
		{name: "two_with_nils", comparators: []ast.NodeLess{nil, byLen, nil, byFirst, nil}, want: []string{"c", "a2", "a1", "b2"}},
		{name: "three", comparators: []ast.NodeLess{byLen, byFirst, byLast}, want: []string{"c", "a1", "a2", "b2"}},
		{name: "three_reverse", comparators: []ast.NodeLess{byLen, byFirst, byLast}, reverse: true, want: []string{"b2", "a2", "a1", "c"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opt := ast.ReverseOrdering(tc.reverse)
			got := sortNames(input, chainNodeLess(tc.comparators), opt)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("chainNodeLess(%s, reverse=%t) diff (-want +got):\n%s", tc.name, tc.reverse, diff)
			}
			var ref ast.NodeLess
			for _, less := range tc.comparators {
				ref = ast.ChainNodeLess(ref, less)
			}
			if diff := cmp.Diff(sortNames(input, ref, opt), got); diff != "" {
				t.Errorf("chainNodeLess(%s, reverse=%t) diverged from ast.ChainNodeLess (-want +got):\n%s", tc.name, tc.reverse, diff)
			}
		})
	}
}

func TestChainNodeLessCallCount(t *testing.T) {
	const count = 30
	nodeA, nodeB := node("a"), node("b")
	tests := []struct {
		name        string
		deciderIdx  int
		deciderLess bool
		wantLess    bool
		wantCalls   int
	}{
		{name: "all_tie", deciderIdx: -1, wantCalls: 2*count - 1},
		{name: "first_decides_less", deciderIdx: 0, deciderLess: true, wantLess: true, wantCalls: 1},
		{name: "middle_decides_greater", deciderIdx: 10, wantCalls: 2*10 + 2},
		{name: "last_decides_less", deciderIdx: count - 1, deciderLess: true, wantLess: true, wantCalls: 2*count - 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			comparators := make([]ast.NodeLess, count)
			for i := 0; i < count; i++ {
				idx := i
				comparators[i] = func(_, a, b *ast.Node, _ bool) bool {
					calls++
					if idx != tc.deciderIdx {
						return false
					}
					if tc.deciderLess {
						return a == nodeA && b == nodeB
					}
					return a == nodeB && b == nodeA
				}
			}
			less := chainNodeLess(comparators)
			if got := less(nil, nodeA, nodeB, true); got != tc.wantLess {
				t.Errorf("chainNodeLess(%s)(a, b) = %t, want %t", tc.name, got, tc.wantLess)
			}
			if calls != tc.wantCalls {
				t.Errorf("chainNodeLess(%s) comparator calls = %d, want %d", tc.name, calls, tc.wantCalls)
			}
		})
	}
}

func TestProcessFieldSortOrderManyRules(t *testing.T) {
	rules := map[string][]string{config.RootName: {"root_second", "parent_29", "unmatched", "root_first"}}
	for i := 0; i < 30; i++ {
		rules[fmt.Sprintf("parent_%02d", i)] = []string{"third", "first", "second"}
	}
	makeNodes := func() []*ast.Node {
		return []*ast.Node{
			node("parent_29", node("second"), node("third"), node("first")),
			node("root_first"), node("unmatched", node("b"), node("c"), node("a")), node("root_second"),
		}
	}
	tests := []struct {
		name    string
		reverse bool
		want    []*ast.Node
	}{{
		name: "ascending",
		want: []*ast.Node{
			node("root_second"), node("parent_29", node("third"), node("first"), node("second")),
			node("unmatched", node("a"), node("b"), node("c")), node("root_first"),
		},
	}, {
		name:    "reverse",
		reverse: true,
		want: []*ast.Node{
			node("root_first"), node("unmatched", node("c"), node("b"), node("a")),
			node("parent_29", node("second"), node("first"), node("third")), node("root_second"),
		},
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nodes := makeNodes()
			cfg := config.Config{FieldSortOrder: rules, SortFieldsByFieldName: true, ReverseSort: tc.reverse}
			if err := Process(nil, nodes, cfg); err != nil {
				t.Fatalf("Process(nil, %s, cfg) got error %v, want nil", tc.name, err)
			}
			if diff := cmp.Diff(tc.want, nodes); diff != "" {
				t.Errorf("Process(nil, %s, cfg) diff (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}

func TestProcessFieldSortOrderUnsortedErrorManyRules(t *testing.T) {
	rules := map[string][]string{"parent_00": {}}
	for i := 1; i < 30; i++ {
		rules[fmt.Sprintf("parent_%02d", i)] = []string{"a", "b"}
	}
	cfg := config.Config{FieldSortOrder: rules, SortFieldsByFieldName: true, RequireFieldSortOrderToMatchAllFieldsInNode: true}
	nodes := []*ast.Node{node("parent_00", &ast.Node{Name: "b", Start: ast.Position{Line: 2}}, &ast.Node{Name: "a", Start: ast.Position{Line: 3}})}
	var unsortedErr *UnsortedFieldsError
	if err := Process(nil, nodes, cfg); !errors.As(err, &unsortedErr) {
		t.Fatalf("Process(nil, nodes, cfg) got error %v, want *UnsortedFieldsError", err)
	}
	got := make(map[unsortedField]int, len(unsortedErr.UnsortedFields))
	for _, f := range unsortedErr.UnsortedFields {
		got[f]++
	}
	want := map[unsortedField]int{
		{FieldName: "a", Line: 3, ParentFieldName: "parent_00"}: 1,
		{FieldName: "b", Line: 2, ParentFieldName: "parent_00"}: 1,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Process(nil, nodes, cfg) UnsortedFields diff (-want +got):\n%s", diff)
	}
}

func TestProcessSortRepeatedFieldsBySubfieldManyRules(t *testing.T) {
	subfields := make([]string, 0, 30)
	for i := 0; i < 28; i++ {
		subfields = append(subfields, fmt.Sprintf("item_%02d.key", i))
	}
	subfields = append(subfields, "target.key", "target.secondary")
	targetNode := func(key, secondary string) *ast.Node {
		return node("target", valueNode("key", key), valueNode("secondary", secondary))
	}
	nodes := []*ast.Node{
		targetNode(`"b"`, `"2"`), targetNode(`"a"`, `"2"`), targetNode(`"a"`, `"1"`),
		valueNode("label", `"z"`), valueNode("label", `"a"`),
	}
	cfg := config.Config{SortRepeatedFieldsByContent: true, SortRepeatedFieldsBySubfield: subfields}
	if err := Process(nil, nodes, cfg); err != nil {
		t.Fatalf("Process(nil, nodes, cfg) got error %v, want nil", err)
	}
	want := []*ast.Node{
		targetNode(`"a"`, `"1"`), targetNode(`"a"`, `"2"`), targetNode(`"b"`, `"2"`),
		valueNode("label", `"a"`), valueNode("label", `"z"`),
	}
	if diff := cmp.Diff(want, nodes); diff != "" {
		t.Errorf("Process(nil, nodes, 30-rule subfield cfg) diff (-want +got):\n%s", diff)
	}
}

func BenchmarkProcessFieldSortOrder(b *testing.B) {
	for _, n := range []int{5, 20, 30} {
		b.Run(fmt.Sprintf("rules_%d", n), func(b *testing.B) {
			rules := make(map[string][]string, n)
			for i := 0; i < n; i++ {
				rules[fmt.Sprintf("parent_%02d", i)] = []string{"third", "first", "second"}
			}
			cfg := config.Config{FieldSortOrder: rules, SortFieldsByFieldName: true}
			unmatchedTmpl := []*ast.Node{node("d"), node("c"), node("b"), node("a")}
			matchedTmpl := []*ast.Node{node("second"), node("first"), node("third")}
			unmatched, matched := node("unmatched", make([]*ast.Node, 4)...), node("parent_00", make([]*ast.Node, 3)...)
			rootTmpl, root := []*ast.Node{unmatched, matched}, make([]*ast.Node, 2)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				copy(unmatched.Children, unmatchedTmpl)
				copy(matched.Children, matchedTmpl)
				copy(root, rootTmpl)
				if err := Process(nil, root, cfg); err != nil {
					b.Fatalf("Process(nil, root, rules_%d) = %v, want nil", n, err)
				}
			}
		})
	}
}

func BenchmarkProcessSortRepeatedFieldsBySubfield(b *testing.B) {
	for _, n := range []int{5, 20, 30} {
		b.Run(fmt.Sprintf("rules_%d", n), func(b *testing.B) {
			subfields := make([]string, 0, n)
			for i := 0; i < n-1; i++ {
				subfields = append(subfields, fmt.Sprintf("item_%02d.key", i))
			}
			cfg := config.Config{SortRepeatedFieldsBySubfield: append(subfields, "target.key")}
			tmpl := make([]*ast.Node, 4)
			for i, v := range []string{`"d"`, `"c"`, `"b"`, `"a"`} {
				tmpl[i] = node("target", valueNode("key", v))
			}
			nodes := make([]*ast.Node, len(tmpl))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				copy(nodes, tmpl)
				if err := Process(nil, nodes, cfg); err != nil {
					b.Fatalf("Process(nil, nodes, rules_%d) = %v, want nil", n, err)
				}
			}
		})
	}
}
