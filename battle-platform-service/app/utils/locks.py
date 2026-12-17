# backend/battle-platform-service/app/utils/locks.py

import threading
from collections.abc import Callable
from functools import wraps
from typing import ParamSpec, TypeVar

P = ParamSpec("P")
R = TypeVar("R")

_lock = threading.Lock()

def synchronized_write[**P, R](func: Callable[P, R]) -> Callable[P, R]:
  """確保方法在互斥鎖保護下原子執行，防止 TOCTOU"""

  @wraps(func)
  def wrapper(*args: P.args, **kwargs: P.kwargs) -> R:
    with _lock:
      return func(*args, **kwargs)

  return wrapper
