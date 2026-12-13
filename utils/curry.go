package utils

// Curry caches one lazily computed result, including a zero value.
type Curry[T any] struct {
	set bool
	val T
}

// Value evaluates setter only when the cache is empty.
func (c *Curry[T]) Value(setter func() T) T {
	if c.set {
		return c.val
	}
	c.val = setter()
	c.set = true
	return c.val
}

// Set replaces the cached result without calling the setter.
func (c *Curry[T]) Set(val T) {
	c.set = true
	c.val = val
}
