// Copyright 2019-present Facebook
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package entgql_test

import (
	"testing"

	"entgo.io/contrib/entgql"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/sqlgraph"
	"github.com/stretchr/testify/require"
)

// Order is applied before the cursor predicate, matching sqlgraph.query.selector.
// The predicate resolves join aliases from that selection.
func TestCursorPredicateJoinAlias(t *testing.T) {
	t.Parallel()

	t.Run("MultiOrder", func(t *testing.T) {
		t.Parallel()
		s := newTodosSelector(dialect.SQLite)
		orderByCategoryText(s)
		applyMultiCursor(t, s, entgql.OrderDirectionAsc, &entgql.Cursor[int]{
			ID:    7,
			Value: []any{"m"},
		}, nil)
		query, args := s.Query()
		require.Equal(t, "SELECT `todos`.`id`, `todos`.`text`, `t1`.`category_text` FROM `todos` LEFT JOIN (SELECT `categories`.`id`, `categories`.`text` AS `category_text` FROM `categories`) AS `t1` ON `todos`.`category_id` = `t1`.`id` WHERE `t1`.`category_text` > ? OR (`t1`.`category_text` = ? AND `todos`.`id` > ?) ORDER BY `t1`.`category_text`", query)
		require.Equal(t, []any{"m", "m", 7}, args)
		require.NotContains(t, query, "`todos`.`category_text`")
	})

	t.Run("MultiOrderDesc", func(t *testing.T) {
		t.Parallel()
		s := newTodosSelector(dialect.SQLite)
		orderByCategoryText(s)
		applyMultiCursor(t, s, entgql.OrderDirectionDesc, &entgql.Cursor[int]{
			ID:    7,
			Value: []any{"m"},
		}, nil)
		query, args := s.Query()
		require.Contains(t, query, "WHERE `t1`.`category_text` < ? OR (`t1`.`category_text` = ? AND `todos`.`id` > ?)")
		require.Equal(t, []any{"m", "m", 7}, args)
		require.NotContains(t, query, "`todos`.`category_text`")
	})

	t.Run("MultiOrderCount", func(t *testing.T) {
		t.Parallel()
		s := newTodosSelector(dialect.SQLite)
		orderByChildrenCount(s)
		preds, err := entgql.MultiCursorsPredicate(&entgql.Cursor[int]{
			ID:    4,
			Value: []any{int64(2)},
		}, nil, &entgql.MultiCursorsOptions{
			FieldID:     "id",
			DirectionID: entgql.OrderDirectionAsc,
			Fields:      []string{"children_count"},
			Directions:  []entgql.OrderDirection{entgql.OrderDirectionAsc},
		})
		require.NoError(t, err)
		for _, p := range preds {
			p(s)
		}
		query, args := s.Query()
		require.Contains(t, query, "WHERE `t1`.`children_count` > ? OR (`t1`.`children_count` = ? AND `todos`.`id` > ?)")
		require.Equal(t, []any{int64(2), int64(2), 4}, args)
		require.NotContains(t, query, "`todos`.`children_count`")
	})

	t.Run("MultiOrderMixedFields", func(t *testing.T) {
		t.Parallel()
		s := newTodosSelector(dialect.SQLite)
		orderByCategoryText(s)
		preds, err := entgql.MultiCursorsPredicate(&entgql.Cursor[int]{
			ID:    7,
			Value: []any{"b", "m"},
		}, nil, &entgql.MultiCursorsOptions{
			FieldID:     "id",
			DirectionID: entgql.OrderDirectionAsc,
			Fields:      []string{"text", "category_text"},
			Directions:  []entgql.OrderDirection{entgql.OrderDirectionAsc, entgql.OrderDirectionAsc},
		})
		require.NoError(t, err)
		preds[0](s)
		query, args := s.Query()
		require.Contains(t, query, "`todos`.`text` > ? OR (`todos`.`text` = ? AND `t1`.`category_text` > ?) OR (`todos`.`text` = ? AND `t1`.`category_text` = ? AND `todos`.`id` > ?)")
		require.Equal(t, []any{"b", "b", "m", "b", "m", 7}, args)
		require.NotContains(t, query, "`todos`.`category_text`")
	})

	t.Run("SingleOrder", func(t *testing.T) {
		t.Parallel()
		s := newTodosSelector(dialect.SQLite)
		orderByCategoryText(s)
		for _, p := range entgql.CursorsPredicate(&entgql.Cursor[int]{ID: 7, Value: "m"}, nil, "id", "category_text", entgql.OrderDirectionAsc) {
			p(s)
		}
		query, args := s.Query()
		require.Contains(t, query, "WHERE (`t1`.`category_text`, `todos`.`id`) > (?, ?)")
		require.Equal(t, []any{"m", 7}, args)
		require.NotContains(t, query, "`todos`.`category_text`")
	})

	t.Run("ParentColumn", func(t *testing.T) {
		t.Parallel()
		s := newTodosSelector(dialect.SQLite)
		preds, err := entgql.MultiCursorsPredicate(&entgql.Cursor[int]{
			ID:    3,
			Value: []any{"b"},
		}, nil, &entgql.MultiCursorsOptions{
			FieldID:     "id",
			DirectionID: entgql.OrderDirectionAsc,
			Fields:      []string{"text"},
			Directions:  []entgql.OrderDirection{entgql.OrderDirectionAsc},
		})
		require.NoError(t, err)
		preds[0](s)
		query, args := s.Query()
		require.Equal(t, "SELECT `todos`.`id`, `todos`.`text` FROM `todos` WHERE `todos`.`text` > ? OR (`todos`.`text` = ? AND `todos`.`id` > ?)", query)
		require.Equal(t, []any{"b", "b", 3}, args)
	})

	t.Run("PostgresQuoting", func(t *testing.T) {
		t.Parallel()
		s := newTodosSelector(dialect.Postgres)
		orderByCategoryText(s)
		applyMultiCursor(t, s, entgql.OrderDirectionAsc, &entgql.Cursor[int]{
			ID:    7,
			Value: []any{"m"},
		}, nil)
		query, _ := s.Query()
		require.Contains(t, query, `WHERE "t1"."category_text" > $1 OR ("t1"."category_text" = $2 AND "todos"."id" > $3)`)
		require.NotContains(t, query, `"todos"."category_text"`)
	})
}

// LimitPerRow clones the selector and overwrites it. The cursor column has to
// be chosen before that replacement, or the join alias is no longer visible.
func TestCursorPredicateJoinAliasLimitPerRow(t *testing.T) {
	t.Parallel()
	s := newTodosSelector(dialect.SQLite)
	orderByCategoryText(s)
	for _, p := range entgql.CursorsPredicate(&entgql.Cursor[int]{ID: 7, Value: "m"}, nil, "id", "category_text", entgql.OrderDirectionAsc) {
		p(s)
	}
	applyMultiCursor(t, s, entgql.OrderDirectionAsc, &entgql.Cursor[int]{
		ID:    7,
		Value: []any{"m"},
	}, nil)
	entgql.LimitPerRow("id", 2)(s)

	query, _ := s.Query()
	require.Contains(t, query, "`t1`.`category_text` > ? OR (`t1`.`category_text` = ? AND `todos`.`id` > ?)")
	require.NotContains(t, query, "`todos`.`category_text`")
	require.Contains(t, query, "WITH `src_query` AS")
}

// after and before are built from one options value. The ID tie-breaker
// appended for the first cursor must not change the second cursor's fields.
func TestMultiCursorAfterAndBefore(t *testing.T) {
	t.Parallel()
	fields := []string{"category_text"}
	opts := &entgql.MultiCursorsOptions{
		FieldID:     "id",
		DirectionID: entgql.OrderDirectionAsc,
		Fields:      fields,
		Directions:  []entgql.OrderDirection{entgql.OrderDirectionAsc},
	}
	s := newTodosSelector(dialect.SQLite)
	orderByCategoryText(s)
	preds, err := entgql.MultiCursorsPredicate(
		&entgql.Cursor[int]{ID: 2, Value: []any{"a"}},
		&entgql.Cursor[int]{ID: 9, Value: []any{"z"}},
		opts,
	)
	require.NoError(t, err)
	require.Len(t, preds, 2)
	require.Equal(t, []string{"category_text"}, opts.Fields)
	require.Equal(t, []string{"category_text"}, fields)
	for _, p := range preds {
		p(s)
	}
	query, args := s.Query()
	require.Contains(t, query, "`t1`.`category_text` > ? OR (`t1`.`category_text` = ? AND `todos`.`id` > ?)")
	require.Contains(t, query, "`t1`.`category_text` > ? OR (`t1`.`category_text` = ? AND `todos`.`id` > ?)")
	require.Equal(t, []any{"a", "a", 2, "z", "z", 9}, args)
	require.NotContains(t, query, "`todos`.`category_text`")
}

func newTodosSelector(driver string) *entsql.Selector {
	b := entsql.Dialect(driver)
	todos := b.Table("todos")
	return b.Select(todos.C("id"), todos.C("text")).From(todos)
}

func orderByCategoryText(s *entsql.Selector) {
	sqlgraph.OrderByNeighborTerms(s, sqlgraph.NewStep(
		sqlgraph.From("todos", "id"),
		sqlgraph.To("categories", "id"),
		sqlgraph.Edge(sqlgraph.M2O, true, "todos", "category_id"),
	), entsql.OrderByField("text", entsql.OrderSelectAs("category_text")))
}

func orderByChildrenCount(s *entsql.Selector) {
	sqlgraph.OrderByNeighborsCount(s, sqlgraph.NewStep(
		sqlgraph.From("todos", "id"),
		sqlgraph.To("todos", "id"),
		sqlgraph.Edge(sqlgraph.O2M, false, "todos", "todo_children"),
	), entsql.OrderSelectAs("children_count"))
}

func applyMultiCursor(t *testing.T, s *entsql.Selector, direction entgql.OrderDirection, after, before *entgql.Cursor[int]) {
	t.Helper()
	preds, err := entgql.MultiCursorsPredicate(after, before, &entgql.MultiCursorsOptions{
		FieldID:     "id",
		DirectionID: entgql.OrderDirectionAsc,
		Fields:      []string{"category_text"},
		Directions:  []entgql.OrderDirection{direction},
	})
	require.NoError(t, err)
	for _, p := range preds {
		p(s)
	}
}
