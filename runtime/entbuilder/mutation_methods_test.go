// Copyright 2019-present Facebook Inc. All rights reserved.
// This source code is licensed under the Apache 2.0 license found
// in the LICENSE file in the root directory of this source tree.

package entbuilder_test

import (
	"context"
	"reflect"
	"testing"

	"entgo.io/ent"
	"entgo.io/ent/dialect/sql"
	"entgo.io/ent/runtime/entbuilder"
	"github.com/stretchr/testify/require"
)

func edgeTestDescriptor() *entbuilder.Descriptor {
	return &entbuilder.Descriptor{
		Name:   "TestEntity",
		IDType: reflect.TypeFor[int](),
		Fields: map[string]entbuilder.FieldSpec{},
		Edges: map[string]entbuilder.EdgeSpec{
			"teams": {Cardinality: entbuilder.M2M, Target: "Team", TargetIDType: reflect.TypeFor[int]()},
			"owner": {Cardinality: entbuilder.O2OUnique, Target: "User", TargetIDType: reflect.TypeFor[int](), Inverse: true},
		},
	}
}

func TestMutation_AddEdgeIDs_M2M(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, edgeTestDescriptor())
	require.NoError(t, m.AddEdgeIDs("teams", 1, 2, 3))
	ids := m.EdgeIDs("teams")
	require.ElementsMatch(t, []any{1, 2, 3}, ids)
	require.ElementsMatch(t, []string{"teams"}, m.AddedEdges())
	added := m.AddedIDs("teams")
	require.ElementsMatch(t, []ent.Value{1, 2, 3}, added)
}

// TestMutation_EdgeIDs_Deterministic covers W2: m.edges[edge] is a set
// (map[any]struct{}), so without sorting, EdgeIDs' returned order — which
// drives the VALUES row order of an M2M join-table INSERT — would vary from
// call to call. Same failure mode as C1 (see sqlspec_test.go's
// TestApplyUpdateSpec_Deterministic), one level down: within a single edge
// rather than across fields/edges.
func TestMutation_EdgeIDs_Deterministic(t *testing.T) {
	var want []any
	for i := 0; i < 50; i++ {
		m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, edgeTestDescriptor())
		require.NoError(t, m.AddEdgeIDs("teams", 5, 3, 1, 4, 2))
		got := m.EdgeIDs("teams")
		if i == 0 {
			want = got
			require.ElementsMatch(t, []any{1, 2, 3, 4, 5}, want)
			continue
		}
		require.Equal(t, want, got, "iteration %d: EdgeIDs order drifted", i)
	}
}

// TestMutation_RemovedEdgeIDs_Deterministic is EdgeIDs_Deterministic's
// RemovedEdgeIDs counterpart.
func TestMutation_RemovedEdgeIDs_Deterministic(t *testing.T) {
	var want []any
	for i := 0; i < 50; i++ {
		m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, edgeTestDescriptor())
		require.NoError(t, m.AddEdgeIDs("teams", 5, 3, 1, 4, 2))
		require.NoError(t, m.RemoveEdgeIDs("teams", 5, 3, 1, 4, 2))
		got := m.RemovedEdgeIDs("teams")
		if i == 0 {
			want = got
			require.ElementsMatch(t, []any{1, 2, 3, 4, 5}, want)
			continue
		}
		require.Equal(t, want, got, "iteration %d: RemovedEdgeIDs order drifted", i)
	}
}

func TestMutation_RemoveEdgeIDs_M2M(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, edgeTestDescriptor())
	require.NoError(t, m.AddEdgeIDs("teams", 1, 2, 3))
	require.NoError(t, m.RemoveEdgeIDs("teams", 2))
	require.ElementsMatch(t, []any{1, 3}, m.EdgeIDs("teams"))
	require.ElementsMatch(t, []any{2}, m.RemovedEdgeIDs("teams"))
	require.ElementsMatch(t, []string{"teams"}, m.RemovedEdges())
	require.ElementsMatch(t, []ent.Value{2}, m.RemovedIDs("teams"))
}

func TestMutation_RemoveEdgeIDs_UniqueErrors(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, edgeTestDescriptor())
	require.NoError(t, m.SetEdgeID("owner", 99))
	require.Error(t, m.RemoveEdgeIDs("owner", 99)) // not allowed on unique edges
}

func TestMutation_SetEdgeID_Unique(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, edgeTestDescriptor())
	require.NoError(t, m.SetEdgeID("owner", 7))
	id, ok := m.EdgeID("owner")
	require.True(t, ok)
	require.Equal(t, 7, id)
	require.ElementsMatch(t, []string{"owner"}, m.AddedEdges())
	require.ElementsMatch(t, []ent.Value{7}, m.AddedIDs("owner"))
}

func TestMutation_ClearEdge(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, edgeTestDescriptor())
	require.NoError(t, m.ClearEdge("owner"))
	require.True(t, m.EdgeCleared("owner"))
	require.ElementsMatch(t, []string{"owner"}, m.ClearedEdges())
}

func TestMutation_ClearEdge_UnknownErrors(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, edgeTestDescriptor())
	require.Error(t, m.ClearEdge("nope"))
}

func TestMutation_ResetEdge_M2M(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, edgeTestDescriptor())
	require.NoError(t, m.AddEdgeIDs("teams", 1, 2))
	require.NoError(t, m.RemoveEdgeIDs("teams", 1))
	require.NoError(t, m.ClearEdge("teams"))
	require.NoError(t, m.ResetEdge("teams"))
	require.Empty(t, m.EdgeIDs("teams"))
	require.Empty(t, m.RemovedEdgeIDs("teams"))
	require.False(t, m.EdgeCleared("teams"))
}

func TestMutation_AddEdgeIDs_TypeMismatch(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, edgeTestDescriptor())
	require.Error(t, m.AddEdgeIDs("teams", "not-an-int")) // string into int-keyed edge
}

func TestMutation_IDRoundTrip(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, testDescriptor())
	_, ok := m.ID()
	require.False(t, ok)
	m.SetID(42)
	id, ok := m.ID()
	require.True(t, ok)
	require.Equal(t, 42, id)
}

// TestMutation_IDTypedReturn pins the static type of m.ID() to the second
// type parameter I, so per-entity mutations preserve the typed ID accessor
// that consumer hooks rely on (e.g. `id, _ := m.ID()` where id is uuid.UUID).
func TestMutation_IDTypedReturn(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, testDescriptor())
	m.SetID(42)
	id, ok := m.ID()
	require.True(t, ok)
	// Static type check: this line compiles only when m.ID() returns int.
	// If the second type param is dropped or ID() reverts to (any, bool),
	// the assignment fails the build — which is exactly the regression we
	// are guarding against.
	typed := []int{id}
	require.Equal(t, []int{42}, typed)
}

func idFieldDescriptor() *entbuilder.Descriptor {
	desc := testDescriptor()
	desc.IDField = "id"
	return desc
}

// TestMutation_SetField_IDField_CreateRoutesToSetID guards the happy path:
// a user-defined ID field's Set (F.ID.Set(v), routed through SetField like
// any other field — see Descriptor.IDField) still works at create time.
func TestMutation_SetField_IDField_CreateRoutesToSetID(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, idFieldDescriptor())
	require.NoError(t, m.SetField("id", 7))
	id, ok := m.ID()
	require.True(t, ok)
	require.Equal(t, 7, id)
}

// TestMutation_SetField_IDField_UpdateErrors is the regression test for the
// silent-row-retargeting bug: old codegen made SetID structurally
// unreachable from an update builder (no such method existed); now that
// F.ID.Set reaches SetField like any other field, SetField must reject it
// on Update/UpdateOne itself, or sqlSave's WHERE-row target (m.id) could be
// silently swapped out from under an in-flight update. I3 widened the gate
// to reject on every non-Create op (Delete/DeleteOne included), fail-closed,
// since a user-defined ID is never a m.desc.Fields key and previously erred
// "unknown field" there; this test covers both op families.
func TestMutation_SetField_IDField_UpdateErrors(t *testing.T) {
	for _, op := range []ent.Op{ent.OpUpdate, ent.OpUpdateOne, ent.OpDelete, ent.OpDeleteOne} {
		m := entbuilder.NewMutation[testEntity, int](nil, op, idFieldDescriptor())
		err := m.SetField("id", 7)
		require.Error(t, err)
		require.Contains(t, err.Error(), "immutable")
		_, ok := m.ID()
		require.False(t, ok, "a rejected SetField must not have moved m.id")
	}
}

func TestMutation_IDs_RejectsNonUpdateDelete(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, testDescriptor())
	_, err := m.IDs(context.Background())
	require.Error(t, err)
}

func TestMutation_IDs_UsesIDsFunc(t *testing.T) {
	desc := testDescriptor()
	desc.IDsFn = func(ctx context.Context, c any, preds ...func(*sql.Selector)) ([]any, error) {
		return []any{1, 2, 3}, nil
	}
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, desc)
	m.SetIDsFunc(func(ctx context.Context, preds ...func(*sql.Selector)) ([]any, error) {
		return desc.IDsFn(ctx, nil, preds...)
	})
	ids, err := m.IDs(context.Background())
	require.NoError(t, err)
	require.Equal(t, []int{1, 2, 3}, ids)
}

func TestMutation_WhereP(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, testDescriptor())
	p1 := func(s *sql.Selector) { s.Where(sql.EQ("id", 1)) }
	p2 := func(s *sql.Selector) { s.Where(sql.False()) }
	m.WhereP(p1, p2)
	require.Len(t, m.MutationPredicates(), 2)
}

func TestMutation_AddPredicate(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, testDescriptor())
	m.AddPredicate(func(s *sql.Selector) {})
	require.Len(t, m.MutationPredicates(), 1)
}

func appendDescriptor() *entbuilder.Descriptor {
	return &entbuilder.Descriptor{
		Name:   "TestEntity",
		IDType: reflect.TypeFor[int](),
		Fields: map[string]entbuilder.FieldSpec{
			"tags": {Type: reflect.TypeFor[[]string](), GoName: "Tags"},
		},
		Edges: map[string]entbuilder.EdgeSpec{},
	}
}

func TestMutation_AppendField_RoundTrip(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, appendDescriptor())
	want := []string{"a", "b"}
	require.NoError(t, m.AppendField("tags", want))
	got, ok := m.AppendedField("tags")
	require.True(t, ok)
	require.Equal(t, want, got)
}

func TestMutation_AppendedField_Unset(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, appendDescriptor())
	v, ok := m.AppendedField("tags")
	require.False(t, ok)
	require.Nil(t, v)
}

func TestMutation_AppendField_UnknownField_Errors(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, appendDescriptor())
	require.Error(t, m.AppendField("nonexistent", []string{"x"}))
}

func TestMutation_AppendField_TypeMismatch_Errors(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, appendDescriptor())
	// []int is not []string
	err := m.AppendField("tags", []int{1, 2})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unexpected type")
}

func TestMutation_ResetField_ClearsAppended(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, appendDescriptor())
	require.NoError(t, m.AppendField("tags", []string{"x"}))
	_, ok := m.AppendedField("tags")
	require.True(t, ok)
	require.NoError(t, m.ResetField("tags"))
	_, ok = m.AppendedField("tags")
	require.False(t, ok)
}

func immutableEdgeDescriptor() *entbuilder.Descriptor {
	return &entbuilder.Descriptor{
		Name:   "TestEntity",
		IDType: reflect.TypeFor[int](),
		Fields: map[string]entbuilder.FieldSpec{},
		Edges: map[string]entbuilder.EdgeSpec{
			"owner": {Cardinality: entbuilder.O2OUnique, Target: "User", TargetIDType: reflect.TypeFor[int](), Immutable: true},
			"teams": {Cardinality: entbuilder.M2M, Target: "Team", TargetIDType: reflect.TypeFor[int](), Immutable: true},
		},
	}
}

// TestMutation_SetEdgeID_ImmutableOnUpdate is C1's regression test: old
// codegen enforced immutable edges structurally (no Set<E>ID on an update
// builder); now that E.<Edge>.SetID/F.<EdgeField>.Set both reach SetEdgeID
// like any other builder method, SetEdgeID must reject on Update/UpdateOne
// itself, or the write silently no-ops (mutation accepts it, sqlSave never
// reads it — proved against edgeschema.Friendship in the final review).
func TestMutation_SetEdgeID_ImmutableOnUpdate(t *testing.T) {
	for _, op := range []ent.Op{ent.OpUpdate, ent.OpUpdateOne} {
		m := entbuilder.NewMutation[testEntity, int](nil, op, immutableEdgeDescriptor())
		err := m.SetEdgeID("owner", 7)
		require.Error(t, err)
		require.Contains(t, err.Error(), "immutable")
		_, ok := m.EdgeID("owner")
		require.False(t, ok, "a rejected SetEdgeID must not have recorded a neighbor")
	}
}

// TestMutation_SetEdgeID_ImmutableOnCreate confirms Create is unaffected —
// an immutable edge is still settable once, at creation, mirroring
// FieldSpec.Immutable's Create/Update split.
func TestMutation_SetEdgeID_ImmutableOnCreate(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpCreate, immutableEdgeDescriptor())
	require.NoError(t, m.SetEdgeID("owner", 7))
	id, ok := m.EdgeID("owner")
	require.True(t, ok)
	require.Equal(t, 7, id)
}

func TestMutation_AddEdgeIDs_ImmutableOnUpdate(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, immutableEdgeDescriptor())
	err := m.AddEdgeIDs("teams", 1, 2)
	require.Error(t, err)
	require.Contains(t, err.Error(), "immutable")
	require.Empty(t, m.EdgeIDs("teams"))
}

func TestMutation_RemoveEdgeIDs_ImmutableOnUpdate(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, immutableEdgeDescriptor())
	err := m.RemoveEdgeIDs("teams", 1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "immutable")
}

func TestMutation_ClearEdge_ImmutableOnUpdate(t *testing.T) {
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdate, immutableEdgeDescriptor())
	err := m.ClearEdge("owner")
	require.Error(t, err)
	require.Contains(t, err.Error(), "immutable")
	require.False(t, m.EdgeCleared("owner"))
}

// TestMutation_SetFieldDefault_ImmutableUpdateDefault is I2's regression
// test: an Immutable()+UpdateDefault() field's computed update-default must
// still land via the defaults() path (SetFieldDefault, which skips
// checkImmutable), while a direct user write to the same field through
// SetField on an update op must still be rejected.
func TestMutation_SetFieldDefault_ImmutableUpdateDefault(t *testing.T) {
	desc := &entbuilder.Descriptor{
		Name:   "TestEntity",
		IDType: reflect.TypeFor[int](),
		Fields: map[string]entbuilder.FieldSpec{
			"updated_at": {Type: reflect.TypeFor[string](), GoName: "UpdatedAt", Immutable: true},
		},
		Edges: map[string]entbuilder.EdgeSpec{},
	}
	m := entbuilder.NewMutation[testEntity, int](nil, ent.OpUpdateOne, desc)

	// defaults() path: SetFieldDefault bypasses checkImmutable.
	require.NoError(t, m.SetFieldDefault("updated_at", "now"))
	v, ok := m.Field("updated_at")
	require.True(t, ok)
	require.Equal(t, "now", v)

	// direct user write: SetField still rejects on the same immutable field.
	err := m.SetField("updated_at", "user-supplied")
	require.Error(t, err)
	require.Contains(t, err.Error(), "immutable")
}

// Compile-time check; will fail to compile if interface drifts.
var _ ent.Mutation = (*entbuilder.Mutation[testEntity, int])(nil)
