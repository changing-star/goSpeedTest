package stats

import (
	"math"
	"sort"
)

func Average(values []float64) float64 {
	var sum float64
	for _, value := range values {
		sum += value
	}
	return sum / float64(len(values))
}

func Median(values []float64) float64 {
	vals := make([]float64, len(values))
	copy(vals, values)

	sort.Float64s(vals)

	n := len(vals)

	if n%2 == 1 {
		return vals[n/2]
	}

	return (vals[n/2-1] + vals[n/2]) / 2

}
func Quartile(values []float64, percentile float64) float64 {
	vals := make([]float64, len(values))
	copy(vals, values)

	sort.Float64s(vals)

	pos := float64(len(vals)-1) * percentile
	base := int(math.Floor(pos))
	rest := pos - float64(base)

	if base+1 < len(vals) {
		return values[base] + rest*(values[base+1]-values[base])
	}
	return values[base]
}

func Jitter(values []float64) float64 {
	var sum float64
	for i := 0; i < len(values)-1; i++ {
		sum += math.Abs(values[i] - values[i+1])
	}

	return sum / float64(len(values)-1)
}
