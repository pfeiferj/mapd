package utils

import (
	"slices"
	"testing"
)

func TestCurryCachesZero(t *testing.T) {
	var cache Curry[int]
	calls := 0
	load := func() int {
		calls++
		return 0
	}
	first, second := cache.Value(load), cache.Value(load)
	if first != 0 || second != 0 || calls != 1 {
		t.Fatalf("zero result should be cached, got %d loads", calls)
	}
	cache.Set(7)
	if got := cache.Value(load); got != 7 || calls != 1 {
		t.Errorf("after Set: value %d, loads %d", got, calls)
	}
}

func TestCurryRetriesAfterPanic(t *testing.T) {
	var cache Curry[int]
	func() {
		defer func() {
			if r := recover(); r != "load failed" {
				t.Fatalf("unexpected panic: %v", r)
			}
		}()
		cache.Value(func() int { panic("load failed") })
	}()
	if got := cache.Value(func() int { return 42 }); got != 42 {
		t.Errorf("failed computation left a cached value: got %d, want 42", got)
	}
}

func TestCurryList(t *testing.T) {
	var list CurryList[int]
	var loads []int
	list.Init(func(i int) int {
		loads = append(loads, i)
		return i * 10
	}, 4)
	list.Set(5, 1)
	if list.Len() != 4 || len(loads) != 0 {
		t.Fatalf("before reading: length %d, loaded %v", list.Len(), loads)
	}
	*list.AtPtr(2) += 3
	if got := list.At(2); got != 23 || !slices.Equal(loads, []int{2}) {
		t.Fatalf("after pointer mutation: got %d, loaded %v", got, loads)
	}
	for range 2 {
		if got := list.Slice(); !slices.Equal(got, []int{0, 5, 23, 30}) {
			t.Errorf("materialized list: %v", got)
		}
	}
	if !slices.Equal(loads, []int{2, 0, 3}) {
		t.Errorf("loaded indices %v, want [2 0 3]", loads)
	}
	list.Init(func(int) int { return 8 }, 1)
	if got := list.Slice(); !slices.Equal(got, []int{8}) {
		t.Errorf("after reinitialization: %v", got)
	}
}
