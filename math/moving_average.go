package math

// MovingAverage smooths samples over a fixed window seeded by the first update.
type MovingAverage struct {
	values      []float64
	index       int
	size        int
	initialized bool
	Estimate    float64
}

// Init allocates a window of size samples.
func (a *MovingAverage) Init(size int) {
	a.size = size
	a.values = make([]float64, size)
	a.initialized = false
	a.index = 0
}

// Reset makes the next update reseed the entire window.
func (a *MovingAverage) Reset() {
	a.initialized = false
}

// Update returns the window mean after replacing a zero input with 0.01.
func (a *MovingAverage) Update(val float64) float64 {
	corrected := val
	if corrected == 0 { // prevent divide by zero issues
		corrected = 0.01
	}
	if !a.initialized {
		for i := range a.values {
			a.values[i] = corrected
		}
		a.initialized = true
		a.Estimate = corrected
		return corrected
	}
	a.index++
	a.index %= a.size
	a.values[a.index] = corrected
	total := 0.0
	for _, v := range a.values {
		total += v
	}
	a.Estimate = total / float64(a.size)
	return a.Estimate
}

// Raw returns the current sample before averaging.
func (a *MovingAverage) Raw() float64 {
	return a.values[a.index]
}
