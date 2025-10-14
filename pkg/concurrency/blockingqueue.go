package concurrency

import (
	"context"
	"sync"
)

type OverflowPolicy int

const (
	// Block: wait until space is available or ctx/Close() ends it.
	Block OverflowPolicy = iota
	// DropNewest: reject the incoming item when full.
	DropNewest
	// DropOldest: evict one oldest item to make room for the new one.
	DropOldest
	// TryOnly: non-blocking; enqueue only if space is available.
	TryOnly
)

type PushResult struct {
	Enqueued bool // whether ev was enqueued
	Dropped  int  // number of evictions to make room (typically 0 or 1)
}

type Stats struct {
	Enqueued      uint64
	DroppedOldest uint64
	DroppedNewest uint64
}

type blockingQueueOption[T any] func(*BlockingQueue[T])

func WithCapacity[T any](cap int) blockingQueueOption[T] {
	return func(bq *BlockingQueue[T]) {
		bq.capacity = cap
	}
}

func WithDefaultOverflowPolicy[T any](p OverflowPolicy) blockingQueueOption[T] {
	return func(bq *BlockingQueue[T]) {
		bq.defaultPolicy = p
	}
}

type BlockingQueue[T any] struct {
	mu            sync.Mutex
	cv            *sync.Cond
	buf           []T
	head, tail    int
	size          int
	capacity      int
	closed        bool
	defaultPolicy OverflowPolicy
	stats         Stats
}

func NewBlockingQueue[T any](opts ...blockingQueueOption[T]) *BlockingQueue[T] {
	bq := &BlockingQueue[T]{capacity: 16, defaultPolicy: DropOldest}
	for _, opt := range opts {
		opt(bq)
	}

	if bq.capacity <= 0 {
		bq.capacity = 16
	}
	bq.buf = make([]T, bq.capacity)

	bq.cv = sync.NewCond(&bq.mu)
	return bq
}

// Push uses the default overflow policy without caller-provided context.
// If the default policy is Block, it uses context.Background().
func (bq *BlockingQueue[T]) Push(ev T) (PushResult, error) {
	return bq.PushCtx(context.Background(), ev, bq.defaultPolicy)
}

// TryPush is a convenience for TryOnly.
func (bq *BlockingQueue[T]) TryPush(ev T) (bool, error) {
	res, err := bq.PushCtx(context.Background(), ev, TryOnly)
	return res.Enqueued, err
}

// PushCtx enqueues with an explicit policy. For Block, it waits until space
// is available or ctx is done or the queue is closed.
func (bq *BlockingQueue[T]) PushCtx(ctx context.Context, ev T, policy OverflowPolicy) (PushResult, error) {
	bq.mu.Lock()
	defer bq.mu.Unlock()

	if bq.closed {
		var zero PushResult
		return zero, nil
	}

	dropped := 0
	switch policy {
	case TryOnly:
		if bq.size == bq.capacity {
			return PushResult{Enqueued: false}, nil
		}

	case Block:
		for !bq.closed && bq.size == bq.capacity {
			// cooperative ctx check; Wait cannot be context-aware
			if err := ctx.Err(); err != nil {
				return PushResult{}, err
			}

			bq.cv.Wait()
		}

		if bq.closed {
			return PushResult{}, nil
		}

	case DropNewest:
		if bq.size == bq.capacity {
			bq.stats.DroppedNewest++
			return PushResult{Enqueued: false, Dropped: 1}, nil
		}

	// DropOldest is also the default case
	case DropOldest:
		fallthrough
	default:
		if bq.size == bq.capacity {
			bq.dropOldestLocked()
			bq.stats.DroppedOldest++
			dropped++
		}
	}

	// Good to enqueue
	bq.buf[bq.tail] = ev
	bq.tail = (bq.tail + 1) % bq.capacity
	bq.size++
	bq.stats.Enqueued++
	bq.cv.Signal() // intentional signal under lock
	return PushResult{Enqueued: true, Dropped: dropped}, nil
}

// Pop blocks until an item is available or Close is called.
// Returns false when queue is closed and empty.
func (bq *BlockingQueue[T]) Pop() (T, bool) {
	bq.mu.Lock()
	for !bq.closed && bq.size == 0 {
		bq.cv.Wait()
	}

	if bq.size == 0 && bq.closed {
		bq.mu.Unlock()
		var zero T
		return zero, false
	}

	ev := bq.buf[bq.head]
	bq.dropOldestLocked()
	bq.cv.Signal()
	bq.mu.Unlock()
	return ev, true
}

// Drain returns all queued items in FIFO order and empties the queue.
func (bq *BlockingQueue[T]) Drain() []T {
	bq.mu.Lock()
	n := bq.size
	if n == 0 {
		bq.mu.Unlock()
		return nil
	}

	out := make([]T, n)
	var zero T
	for i := range n {
		idx := (bq.head + i) % bq.capacity
		out[i] = bq.buf[idx]
		bq.buf[idx] = zero
	}

	bq.head, bq.tail, bq.size = 0, 0, 0
	bq.cv.Signal()
	bq.mu.Unlock()
	return out
}

// Close unblocks waiters and prevents further enqueues.
func (bq *BlockingQueue[T]) Close() {
	bq.mu.Lock()
	bq.closed = true
	bq.cv.Broadcast()
	bq.mu.Unlock()
}

// Stats returns a copy of the current counters.
func (bq *BlockingQueue[T]) Stats() Stats {
	bq.mu.Lock()
	s := bq.stats
	bq.mu.Unlock()
	return s
}

// dropOldestLocked removes the head element. Caller must hold the lock.
func (bq *BlockingQueue[T]) dropOldestLocked() {
	if bq.size == 0 {
		return
	}

	var zero T
	bq.buf[bq.head] = zero
	bq.head = (bq.head + 1) % bq.capacity
	bq.size--
}
