package event_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	articlecontract "github.com/snykk/go-rest-boilerplate/internal/modules/article/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// Subscribe makes the bus run DeleteForArticle with the article's ID when ArticleDeleted is published, and has
// the bus log the use case's failure, since a handler has no caller to return it to. The failure's record holds
// an error_stack running from where errstack recorded the failure through the handler and the bus, and none
// when the failure carries no stack.
func TestSubscribe(t *testing.T) {
	tCases := []struct {
		name        string
		mock        func(f *fixture)
		wantLogs    []string
		wantStack   bool
		wantFirst   string
		wantThrough []string
	}{
		{
			name: "a deleted article's comments are deleted",
			mock: func(f *fixture) {
				f.useCases.EXPECT().DeleteForArticle(gomock.Any(), articleID).Return(nil)
			},
		},
		{
			name: "a failure is returned to the bus, which logs it",
			mock: func(f *fixture) {
				f.useCases.EXPECT().DeleteForArticle(gomock.Any(), articleID).Return(errStoreDown)
			},
			wantLogs: []string{"comment.article-deleted", articleID, errStoreDown.Error()},
		},
		{
			name: "a failure errstack recorded is logged with its stack",
			mock: func(f *fixture) {
				f.useCases.EXPECT().DeleteForArticle(gomock.Any(), articleID).
					DoAndReturn(func(context.Context, string) error { return errstack.Wrap(errStoreDown, "store") })
			},
			wantLogs:  []string{"comment.article-deleted", articleID, errStoreDown.Error()},
			wantStack: true,
			wantFirst: "internal/modules/comment/transport/event/handler_test.go:",
			wantThrough: []string{
				"internal/modules/comment/transport/event/article_deleted.go:",
				"internal/platform/events/bus.go:",
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.mock(f)

			f.bus.Publish(t.Context(), articlecontract.ArticleDeleted{
				ID: articleID,
				At: time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC),
			})

			for _, want := range tc.wantLogs {
				if !strings.Contains(f.logs.String(), want) {
					t.Errorf("logs = %s, want %q logged", f.logs, want)
				}
			}
			if len(tc.wantLogs) == 0 {
				if f.logs.Len() != 0 {
					t.Errorf("logs = %s, want none", f.logs)
				}
				return
			}

			lines := slices.Collect(strings.Lines(f.logs.String()))
			if len(lines) != 1 {
				t.Fatalf("log lines = %d, want 1: %s", len(lines), f.logs)
			}
			var record map[string]any
			if err := json.Unmarshal([]byte(lines[0]), &record); err != nil {
				t.Fatalf("log line %s is not JSON: %v", lines[0], err)
			}

			stack, logged := record["error_stack"]
			if !tc.wantStack {
				if logged {
					t.Errorf("error_stack = %v, want none", stack)
				}
				return
			}
			frames, isArray := stack.([]any)
			if !isArray || len(frames) == 0 {
				t.Fatalf("error_stack = %v, want a JSON array of frames", stack)
			}
			if first := fmt.Sprint(frames[0]); !strings.HasPrefix(first, tc.wantFirst) {
				t.Errorf("error_stack[0] = %q, want a frame starting with %q", first, tc.wantFirst)
			}
			for _, want := range tc.wantThrough {
				through := func(frame any) bool { return strings.HasPrefix(fmt.Sprint(frame), want) }
				if !slices.ContainsFunc(frames, through) {
					t.Errorf("error_stack = %v, want a frame starting with %q", frames, want)
				}
			}
		})
	}
}
