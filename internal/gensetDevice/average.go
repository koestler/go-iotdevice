package gensetDevice

import "math"

// Average computes a moving average over a fixed-size window.
type Average struct {
	window int
	idx    int // index in the circular buffer where the next value is written
	arr    []float64
}

// NewAverage creates a new Average with the specified window size.
func NewAverage(window int) *Average {
	return &Average{
		window: window,
		arr:    make([]float64, 0, window),
	}
}

func (a *Average) add(value float64) {
	if len(a.arr) < a.window {
		a.arr = append(a.arr, value)
	} else {
		a.arr[a.idx] = value
	}

	a.idx += 1
	a.idx %= a.window
}

func (a *Average) value() float64 {
	if len(a.arr) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range a.arr {
		sum += v
	}
	return sum / float64(len(a.arr))
}

// Update adds a value and returns the new average.
// NaN (sensor unavailable) resets the average and is returned as is.
func (a *Average) Update(value float64) float64 {
	if math.IsNaN(value) {
		a.Reset()
		return value
	}
	a.add(value)
	return a.value()
}

// Reset drops all values added so far.
func (a *Average) Reset() {
	a.arr = a.arr[:0]
	a.idx = 0
}
