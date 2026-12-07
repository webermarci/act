package act_test

import (
	"context"
	"os"
	"strconv"
	"testing"

	"github.com/webermarci/act"
)

func BenchmarkRunListing(b *testing.B) {
	for _, count := range []int{100, 1000} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			task := taskFixture(b, b.TempDir(), "simple")
			for range count {
				createBenchmarkRun(b, task)
			}

			b.Run("ListRunStates", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					states, err := task.ListRunStates()
					if err != nil || len(states) != count {
						b.Fatalf("ListRunStates: got %d states, want %d (%v)", len(states), count, err)
					}
				}
			})

			b.Run("ListRuns", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					runs, err := task.ListRuns()
					if err != nil || len(runs) != count {
						b.Fatalf("ListRuns: got %d runs, want %d (%v)", len(runs), count, err)
					}
				}
			})
		})
	}
}

func BenchmarkRunLifecycle(b *testing.B) {
	b.Run("CreateRun", func(b *testing.B) {
		task := taskFixture(b, b.TempDir(), "simple")
		b.ReportAllocs()
		for b.Loop() {
			run := createBenchmarkRun(b, task)
			b.StopTimer()
			removeBenchmarkRun(b, run)
			b.StartTimer()
		}
	})

	b.Run("Execute", func(b *testing.B) {
		task := taskFixture(b, b.TempDir(), "simple")
		ctx := context.Background()
		var run *act.Run
		b.ReportAllocs()
		for b.Loop() {
			b.StopTimer()
			if run != nil {
				removeBenchmarkRun(b, run)
			}
			run = createBenchmarkRun(b, task)
			b.StartTimer()

			if err := run.Execute(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func createBenchmarkRun(b *testing.B, task *act.Task) *act.Run {
	b.Helper()
	run, err := task.CreateRun("")
	if err != nil {
		b.Fatal(err)
	}
	return run
}

func removeBenchmarkRun(b *testing.B, run *act.Run) {
	b.Helper()
	if err := os.RemoveAll(run.Dir); err != nil {
		b.Fatal(err)
	}
}
