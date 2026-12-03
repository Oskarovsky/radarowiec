package engine

import (
	"sort"
)

// Median returns the median of prices. Empty → 0.
func Median(prices []float64) float64 {
	if len(prices) == 0 {
		return 0
	}
	cp := append([]float64(nil), prices...)
	sort.Float64s(cp)
	n := len(cp)
	if n%2 == 1 {
		return cp[n/2]
	}
	return (cp[n/2-1] + cp[n/2]) / 2
}

type Drift struct {
	Baseline float64
	DeltaAbs float64
	DeltaPct float64
	Triggered bool
}

// EvaluateDrift compares observed vs baseline with pct and absolute thresholds.
func EvaluateDrift(observed, baseline, pctThreshold, absThreshold float64) Drift {
	d := Drift{Baseline: baseline}
	if baseline <= 0 {
		return d
	}
	d.DeltaAbs = observed - baseline
	d.DeltaPct = (d.DeltaAbs / baseline) * 100
	if d.DeltaAbs >= absThreshold && d.DeltaPct >= pctThreshold {
		d.Triggered = true
	}
	return d
}
