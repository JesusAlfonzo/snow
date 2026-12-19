package workers

import (
	"context"
	"testing"
	"time"
)

type stubDueProcessor struct {
	calls     int
	lastAsOf  time.Time
	returnCnt int
}

func (s *stubDueProcessor) ProcessDueSubscriptions(_ context.Context, asOf time.Time) (int, error) {
	s.calls++
	s.lastAsOf = asOf
	return s.returnCnt, nil
}

func TestSubscriptionsWorker_HandleProcessDueSubscriptions(t *testing.T) {
	proc := &stubDueProcessor{returnCnt: 2}
	fixedNow := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)

	w := NewSubscriptionsWorker(proc, nil)
	w.nowFn = func() time.Time { return fixedNow }

	task := NewProcessDueSubscriptionsTask()
	if err := w.HandleProcessDueSubscriptions(context.Background(), task); err != nil {
		t.Fatalf("unexpected error handling task: %v", err)
	}

	if proc.calls != 1 {
		t.Fatalf("expected 1 processor call, got %d", proc.calls)
	}
	if !proc.lastAsOf.Equal(fixedNow) {
		t.Fatalf("expected asOf %v, got %v", fixedNow, proc.lastAsOf)
	}
}
