package pool

import "sync"

type Poolable interface {
	Name() string
	Shutdown()
}

type Pool[I Poolable] struct {
	items map[string]I
	mutex sync.RWMutex
}

func New[I Poolable]() *Pool[I] {
	return &Pool[I]{
		items: make(map[string]I),
	}
}

func (p *Pool[I]) Shutdown() {
	p.mutex.RLock()
	defer p.mutex.RUnlock()
	var wg sync.WaitGroup
	for _, c := range p.items {
		wg.Go(c.Shutdown)
	}
	wg.Wait()
}

func (p *Pool[I]) Add(item I) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.items[item.Name()] = item
}

func (p *Pool[I]) GetByName(name string) (item I, ok bool) {
	p.mutex.RLock()
	defer p.mutex.RUnlock()
	item, ok = p.items[name]
	return
}
