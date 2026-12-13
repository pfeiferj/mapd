package utils

// CurryList lazily caches each element of a fixed-length sequence independently.
type CurryList[T any] struct {
	getter func(int) T
	set    []bool
	val    []T
}

// At returns a copy of the element, loading it on first access.
func (c *CurryList[T]) At(index int) T {
	return *c.AtPtr(index)
}

// AtPtr returns a pointer to the cached element so changes persist across reads.
func (c *CurryList[T]) AtPtr(index int) *T {
	if !c.set[index] {
		c.Set(c.getter(index), index)
	}
	return &c.val[index]
}

// Set stores an element without invoking the getter.
func (c *CurryList[T]) Set(val T, index int) {
	c.set[index] = true
	c.val[index] = val
}

// Len includes elements that have not yet been loaded.
func (c *CurryList[T]) Len() int {
	return len(c.val)
}

// Init prepares an empty cache backed by the indexed getter.
func (c *CurryList[T]) Init(getter func(int) T, length int) {
	c.getter = getter
	c.set = make([]bool, length)
	c.val = make([]T, length)
}

// Slice materializes all elements in index order.
func (c *CurryList[T]) Slice() []T {
	res := make([]T, c.Len())
	for i := range res {
		res[i] = c.At(i)
	}
	return res
}
