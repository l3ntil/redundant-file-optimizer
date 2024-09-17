package util

import (
	"iter"
	"log/slog"
)

// IterMap transforms the given sequence of values with the given function and returns
// a sequence of the values transformed with the given transform function.
func IterMap[I, O any](items iter.Seq[I], transform func(I) O) iter.Seq[O] {
	return func(yield func(O) bool) {
		for item := range items {
			if !yield(transform(item)) {
				return
			}
		}
	}
}

// IterFilterErr returns an iterator with values filtered using the given filter func.
func IterFilterErr[T any](items iter.Seq[T], filter func(T) (bool, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for item := range items {

			slog.Info(":BRUH")
			ok, err := filter(item)
			if err != nil {
				if !yield(item, err) {
					return
				}
			}

			if !ok {
				continue
			}

			if !yield(item, nil) {
				return
			}
		}
	}
}

// IterFirst returns the first value of an iterator and a pull-style iterator
// over the rest of the iterator.
func IterFirst[T any](items iter.Seq[T]) (T, iter.Seq[T]) {
	next, _ := iter.Pull(items)

	firstValue, _ := next()

	return firstValue, func(yield func(T) bool) {
		for value, ok := next(); ok; value, ok = next() {
			if !yield(value) {
				return
			}
		}
	}
}
