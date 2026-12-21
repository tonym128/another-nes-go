// Package ordmap is a map that remembers its insertion order.
//
// The Python tools the Go converter mirrors rely on dict/set iteration order
// (dicts keep insertion order; int sets iterate in table order), and several
// results — colour plans, sfx tables, ROM bytes — depend on it. OrdMap keeps
// the same order in Go.
package ordmap

// Map is an insertion-ordered map. The zero value is not usable; use New.
type Map[K comparable, V any] struct {
	keys []K
	m    map[K]V
}

func New[K comparable, V any]() *Map[K, V] {
	return &Map[K, V]{m: make(map[K]V)}
}

// Len returns the number of entries.
func (o *Map[K, V]) Len() int { return len(o.keys) }

// Get returns the value for k and whether it is present.
func (o *Map[K, V]) Get(k K) (V, bool) {
	v, ok := o.m[k]
	return v, ok
}

// Set stores v for k (appending k to the order if new).
func (o *Map[K, V]) Set(k K, v V) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

// SetDefault returns the value for k, storing v first if k is new.
func (o *Map[K, V]) SetDefault(k K, v V) V {
	if old, ok := o.m[k]; ok {
		return old
	}
	o.keys = append(o.keys, k)
	o.m[k] = v
	return v
}

// Keys returns the keys in insertion order.
func (o *Map[K, V]) Keys() []K {
	out := make([]K, len(o.keys))
	copy(out, o.keys)
	return out
}

// Delete removes k, keeping the order of the rest.
func (o *Map[K, V]) Delete(k K) {
	if _, ok := o.m[k]; !ok {
		return
	}
	delete(o.m, k)
	for i, kk := range o.keys {
		if kk == k {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			break
		}
	}
}
