package sandbox

func (pool *Pool) isClosed() bool {
	pool.activeLock.Lock()
	defer pool.activeLock.Unlock()

	return pool.closed
}

func (pool *Pool) register(sandbox *Sandbox) bool {
	pool.activeLock.Lock()
	defer pool.activeLock.Unlock()

	if pool.closed {
		return false
	}

	pool.active[sandbox] = struct{}{}
	return true
}

// FIX: 持有 activeLock 時對 idle channel 阻塞送出，若 idle 已滿會永久死鎖並卡住所有狀態操作；應在鎖外送出或改用 select 搭配 ctx/timeout。
func (pool *Pool) registerAndEnqueue(sandbox *Sandbox) bool {
	pool.activeLock.Lock()
	defer pool.activeLock.Unlock()

	if pool.closed {
		return false
	}

	pool.active[sandbox] = struct{}{}
	pool.idle <- sandbox
	return true
}

func (pool *Pool) unregister(sandbox *Sandbox) bool {
	pool.activeLock.Lock()
	defer pool.activeLock.Unlock()

	if _, exists := pool.active[sandbox]; !exists {
		return false
	}

	delete(pool.active, sandbox)
	return true
}

func (pool *Pool) closeAndDrain() ([]*Sandbox, bool) {
	pool.activeLock.Lock()
	defer pool.activeLock.Unlock()

	if pool.closed {
		return nil, false
	}

	pool.closed = true
	close(pool.idle)

	targets := make([]*Sandbox, 0, len(pool.active))
	for sandbox := range pool.active {
		targets = append(targets, sandbox)
	}
	clear(pool.active)

	return targets, true
}
