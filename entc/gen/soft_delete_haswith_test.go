// Copyright 2019-present Facebook Inc. All rights reserved.
// This source code is licensed under the Apache 2.0 license found
// in the LICENSE file in the root directory of this source tree.

package gen

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"entgo.io/ent/entc/load"
	"entgo.io/ent/schema/field"

	"github.com/stretchr/testify/require"
)

// TestGraph_Gen_HasWithSoftDeleteFilter verifies that the HasXWith predicate template
// auto-injects sql.FieldIsNull("deleted_at") inside the HasNeighborsWith closure when
// the edge target type has a deleted_at field, and does NOT inject it otherwise.
func TestGraph_Gen_HasWithSoftDeleteFilter(t *testing.T) {
	mod := writeTempModule(t, "softdeletehaswith")
	target := filepath.Join(mod, "ent")

	graph, err := NewGraph(&Config{
		Package: "softdeletehaswith/ent",
		Target:  target,
		Storage: drivers[0],
	}, &load.Schema{
		Name: "Parent",
		Fields: []*load.Field{
			{Name: "name", Info: &field.TypeInfo{Type: field.TypeString}},
		},
		Edges: []*load.Edge{
			{Name: "children", Type: "Child"},
		},
	}, &load.Schema{
		Name: "Child",
		Fields: []*load.Field{
			{Name: "name", Info: &field.TypeInfo{Type: field.TypeString}},
			{Name: "deleted_at", Info: &field.TypeInfo{Type: field.TypeTime, Nillable: true}, Optional: true, Nillable: true},
		},
		Edges: []*load.Edge{
			{Name: "parent", Type: "Parent", RefName: "children", Unique: true, Inverse: true},
		},
	})
	require.NoError(t, err)
	require.NoError(t, graph.Gen())

	// Parent -> Child edge: Child has deleted_at, so E.Children's NewEdge call
	// should carry the soft-delete filter as a neighborFilters argument (the
	// filter is applied by entfield.Edge.HasWith, not inlined in where.go).
	parentWhere, err := os.ReadFile(filepath.Join(target, "parent", "where.go"))
	require.NoError(t, err)
	require.Contains(t, string(parentWhere), `entfield.NewEdge[predicate.Child, int]("children", newChildrenStep, sql.FieldIsNull("deleted_at"))`,
		"E.Children should auto-inject soft-delete filter because Child has deleted_at field")

	// Child -> Parent edge: Parent does NOT have deleted_at, so E.Parent should NOT inject a filter.
	childWhere, err := os.ReadFile(filepath.Join(target, "child", "where.go"))
	require.NoError(t, err)
	require.Contains(t, string(childWhere), `entfield.NewEdge[predicate.Parent, int]("parent", newParentStep)`,
		"E.Parent should not take a neighborFilters argument")
	require.NotContains(t, string(childWhere), `sql.FieldIsNull("deleted_at")`,
		"E.Parent should NOT auto-inject soft-delete filter because Parent has no deleted_at field")

	// Verify generated code compiles.
	// PR 6: WithChildren / WithParent moved from *XQuery methods to
	// root-facade free functions WithParentChildren / WithChildParent.
	testFile := filepath.Join(target, "softdelete_compile_test.go")
	require.NoError(t, os.WriteFile(testFile, []byte(`package ent

import "testing"

func TestSoftDeleteHasWithCompiles(t *testing.T) {
	_ = WithParentChildren
	_ = WithChildParent
}
`), 0644))

	cmd := exec.Command("go", "test", "-mod=mod", "./ent", "-run", "TestSoftDeleteHasWithCompiles", "-count=1")
	cmd.Dir = mod
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	require.NoErrorf(t, err, "go test output:\n%s", out)
}
