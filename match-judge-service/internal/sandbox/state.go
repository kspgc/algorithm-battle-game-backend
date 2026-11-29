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

func (pool *Pool) registerAndEnqueue(sandbox *Sandbox) bool {
	pool.activeLock.Lock()
	defer pool.activeLock.Unlock()

	if pool.closed {
		return false
	}

	select {
	case pool.idle <- sandbox:
		pool.active[sandbox] = struct{}{}
		return true
	default:
		return false
	}
}

func (pool *Pool) markAsInUse(sandbox *Sandbox) bool {
	pool.activeLock.Lock()
	defer pool.activeLock.Unlock()

	if pool.closed {
		return false
	}

	if pool.inUse == nil {
		pool.inUse = make(map[*Sandbox]struct{})
	}
	pool.inUse[sandbox] = struct{}{}
	return true
}

func (pool *Pool) unregister(sandbox *Sandbox) bool {
	pool.activeLock.Lock()
	defer pool.activeLock.Unlock()

	delete(pool.inUse, sandbox)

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

	targets := pool.collectIdleSandboxesLocked()
	clear(pool.active)
	clear(pool.inUse)

	return targets, true
}

func (pool *Pool) collectIdleSandboxesLocked() []*Sandbox {
	targets := make([]*Sandbox, 0, len(pool.active))
	for sandbox := range pool.active {
		if pool.isInUseLocked(sandbox) {
			continue
		}
		targets = append(targets, sandbox)
	}
	return targets
}

func (pool *Pool) isInUseLocked(sandbox *Sandbox) bool {
	_, exists := pool.inUse[sandbox]
	return exists
}
