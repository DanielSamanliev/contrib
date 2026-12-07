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

package todo_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"entgo.io/contrib/entgql"
	"entgo.io/contrib/entgql/internal/todo/ent"
	"entgo.io/contrib/entgql/internal/todo/ent/category"
	"entgo.io/contrib/entgql/internal/todo/ent/enttest"
	"entgo.io/contrib/entgql/internal/todo/ent/migrate"
	"entgo.io/contrib/entgql/internal/todo/ent/predicate"
	"entgo.io/contrib/entgql/internal/todo/ent/todo"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/sql"
	"github.com/stretchr/testify/require"
)

// TestEdgeOrderPagination walks Relay pages ordered by a joined edge field
// or an edge count. The oracle is one ordered query with no cursor. Every
// returned row has a non-NULL sort value; NULL keys are a separate cursor bug.
func TestEdgeOrderPagination(t *testing.T) {
	ctx := context.Background()

	t.Run("CategoryText", func(t *testing.T) {
		ec := openEdgeOrderClient(t)
		cats := map[string]*ent.Category{}
		for _, text := range []string{"m", "a", "z"} {
			cats[text] = ec.Category.Create().SetText(text).SetStatus(category.StatusEnabled).SaveX(ctx)
		}
		// Insertion order is not category-text order. Two todos share "m".
		for _, text := range []string{"m", "z", "a", "m"} {
			ec.Todo.Create().SetText("t-" + text).SetStatus(todo.StatusPending).SetCategory(cats[text]).SaveX(ctx)
		}
		order := []*ent.TodoOrder{{
			Direction: entgql.OrderDirectionAsc,
			Field:     ent.TodoOrderFieldCategoryText,
		}}
		want := orderedTodoIDs(t, ec, nil, todo.ByCategoryField(category.FieldText, sql.OrderSelectAs("category_text")), todo.ByID())
		require.Len(t, want, 4)
		for _, pageSize := range []int{1, 2} {
			got := paginateTodoIDs(t, ec, nil, order, pageSize, len(want))
			require.Equal(t, want, got, "page size %d", pageSize)
		}

		desc := []*ent.TodoOrder{{
			Direction: entgql.OrderDirectionDesc,
			Field:     ent.TodoOrderFieldCategoryText,
		}}
		wantDesc := orderedTodoIDs(t, ec, nil, todo.ByCategoryField(category.FieldText, sql.OrderDesc(), sql.OrderSelectAs("category_text")), todo.ByID())
		gotDesc := paginateTodoIDs(t, ec, nil, desc, 2, len(wantDesc))
		require.Equal(t, wantDesc, gotDesc)
	})

	t.Run("ChildrenCount", func(t *testing.T) {
		ec := openEdgeOrderClient(t)
		// Only parents with children are paginated, so the count alias is never NULL.
		mk := func(text string, n int) {
			parent := ec.Todo.Create().SetText(text).SetStatus(todo.StatusPending).SaveX(ctx)
			for i := 0; i < n; i++ {
				ec.Todo.Create().
					SetText(fmt.Sprintf("%s-child-%d", text, i)).
					SetStatus(todo.StatusPending).
					SetParent(parent).
					SaveX(ctx)
			}
		}
		mk("two-a", 2)
		mk("one", 1)
		mk("two-b", 2)
		pred := todo.HasChildren()
		order := []*ent.TodoOrder{{
			Direction: entgql.OrderDirectionAsc,
			Field:     ent.TodoOrderFieldChildrenCount,
		}}
		want := orderedTodoIDs(t, ec, pred, todo.ByChildrenCount(sql.OrderSelectAs("children_count")), todo.ByID())
		require.Len(t, want, 3)
		for _, pageSize := range []int{1, 2} {
			got := paginateTodoIDs(t, ec, pred, order, pageSize, len(want))
			require.Equal(t, want, got, "page size %d", pageSize)
		}
	})

	t.Run("ParentStatus", func(t *testing.T) {
		ec := openEdgeOrderClient(t)
		mk := func(status todo.Status, n int) {
			parent := ec.Todo.Create().SetText(string(status)).SetStatus(status).SaveX(ctx)
			for i := 0; i < n; i++ {
				ec.Todo.Create().
					SetText(fmt.Sprintf("%s-%d", status, i)).
					SetStatus(todo.StatusPending).
					SetParent(parent).
					SaveX(ctx)
			}
		}
		mk(todo.StatusCompleted, 2)
		mk(todo.StatusPending, 1)
		mk(todo.StatusInProgress, 2)
		pred := todo.HasParent()
		order := []*ent.TodoOrder{{
			Direction: entgql.OrderDirectionAsc,
			Field:     ent.TodoOrderFieldParentStatus,
		}}
		want := orderedTodoIDs(t, ec, pred, todo.ByParentField(todo.FieldStatus, sql.OrderSelectAs("parent_status")), todo.ByID())
		require.Len(t, want, 5)
		got := paginateTodoIDs(t, ec, pred, order, 2, len(want))
		require.Equal(t, want, got)
	})
}

func openEdgeOrderClient(t *testing.T) *ent.Client {
	t.Helper()
	name := strings.ReplaceAll(t.Name(), "/", "_")
	return enttest.Open(
		t, dialect.SQLite,
		fmt.Sprintf("file:%s?mode=memory&cache=shared&_fk=1", name),
		enttest.WithMigrateOptions(migrate.WithGlobalUniqueID(true)),
	)
}

func orderedTodoIDs(t *testing.T, ec *ent.Client, pred predicate.Todo, order ...todo.OrderOption) []int {
	t.Helper()
	q := ec.Todo.Query()
	if pred != nil {
		q.Where(pred)
	}
	nodes, err := q.Order(order...).All(context.Background())
	require.NoError(t, err)
	ids := make([]int, len(nodes))
	for i, n := range nodes {
		ids[i] = n.ID
	}
	return ids
}

func paginateTodoIDs(t *testing.T, ec *ent.Client, pred predicate.Todo, order []*ent.TodoOrder, pageSize, wantCount int) []int {
	t.Helper()
	ctx := context.Background()
	var (
		after *ent.Cursor
		got   []int
		seen  = map[int]struct{}{}
	)
	for page := 0; ; page++ {
		require.Less(t, page, wantCount+1, "pagination did not terminate")
		q := ec.Todo.Query()
		if pred != nil {
			q.Where(pred)
		}
		conn, err := q.Paginate(ctx, after, &pageSize, nil, nil, ent.WithTodoOrder(order))
		require.NoError(t, err)
		require.Equal(t, wantCount, conn.TotalCount)
		if len(conn.Edges) == 0 {
			require.False(t, conn.PageInfo.HasNextPage)
			break
		}
		for _, edge := range conn.Edges {
			_, dup := seen[edge.Node.ID]
			require.False(t, dup, "duplicate id %d on page %d", edge.Node.ID, page)
			seen[edge.Node.ID] = struct{}{}
			got = append(got, edge.Node.ID)
		}
		if !conn.PageInfo.HasNextPage {
			break
		}
		require.NotNil(t, conn.PageInfo.EndCursor)
		after = conn.PageInfo.EndCursor
	}
	return got
}
