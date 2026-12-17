from __future__ import annotations

import threading
import time
import pytest

from app.utils.locks import synchronized_write


def test_synchronized_write_preserves_result_and_metadata() -> None:
    @synchronized_write
    def add(left: int, right: int) -> int:
        """Add two numbers."""
        return left + right

    assert add(1, 2) == 3
    assert add.__name__ == "add"
    assert add.__doc__ == "Add two numbers."


def test_synchronized_write_propagates_exception() -> None:
    @synchronized_write
    def fail() -> None:
        raise ValueError("boom")

    with pytest.raises(ValueError, match="boom"):
        fail()


def test_synchronized_write_prevents_overlapping_execution() -> None:
    state: dict[str, int] = {"active": 0, "max_active": 0}
    state_lock = threading.Lock()

    @synchronized_write
    def critical_section() -> None:
        with state_lock:
            state["active"] += 1
            state["max_active"] = max(state["max_active"], state["active"])
        time.sleep(0.02)
        with state_lock:
            state["active"] -= 1

    threads = [threading.Thread(target=critical_section) for _ in range(4)]

    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()

    assert state["max_active"] == 1
