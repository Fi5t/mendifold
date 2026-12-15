package mesh

import (
	"context"
	"slices"
)

// sortContext keeps cancellation latency bounded even during large topology
// and contact-tree sorts. Sort fixed-size runs and merge with periodic checks.
// Both comparators order by a unique key, so run size cannot affect results.
func sortContext[T any](ctx context.Context, values []T, compare func(T, T) int) error {
	const run = 1024
	if ctx.Done() == nil || len(values) <= run {
		slices.SortFunc(values, compare)
		return ctx.Err()
	}
	scratch := make([]T, len(values))
	var sortRange func([]T) error
	sortRange = func(v []T) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(v) <= run {
			slices.SortFunc(v, compare)
			return nil
		}
		left, right := v[:len(v)/2], v[len(v)/2:]
		if err := sortRange(left); err != nil {
			return err
		}
		if err := sortRange(right); err != nil {
			return err
		}
		for i := range v {
			if i%run == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			if len(right) == 0 || (len(left) > 0 && compare(left[0], right[0]) <= 0) {
				scratch[i], left = left[0], left[1:]
			} else {
				scratch[i], right = right[0], right[1:]
			}
		}
		for start := 0; start < len(v); start += run {
			if err := ctx.Err(); err != nil {
				return err
			}
			copy(v[start:], scratch[start:min(start+run, len(v))])
		}
		return nil
	}
	return sortRange(values)
}
