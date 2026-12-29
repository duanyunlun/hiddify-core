package hcore

import "sync"

// broadcaster fans out values to active subscribers without blocking publishers.
// It replaces the fork-only common/monitoring.Broadcaster.
type broadcaster[T any] struct {
	mu   sync.RWMutex
	subs map[chan T]struct{}
}

func newBroadcaster[T any]() *broadcaster[T] {
	return &broadcaster[T]{subs: make(map[chan T]struct{})}
}

func (b *broadcaster[T]) Subscribe(buffer int) chan T {
	if buffer < 1 {
		buffer = 1
	}
	ch := make(chan T, buffer)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *broadcaster[T]) Unsubscribe(ch chan T) {
	b.mu.Lock()
	if _, ok := b.subs[ch]; ok {
		delete(b.subs, ch)
		close(ch)
	}
	b.mu.Unlock()
}

func (b *broadcaster[T]) Publish(v T) {
	b.mu.RLock()
	for ch := range b.subs {
		select {
		case ch <- v:
		default:
			// Drop oldest item to keep the subscriber up to date under bursts.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- v:
			default:
			}
		}
	}
	b.mu.RUnlock()
}
