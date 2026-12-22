"""Algorithm Battle Game Python Bot SDK.

This module wraps the stdin/stdout protocol between a bot process and the
match judge. A bot subclasses :class:`Bot` and implements ``choose_units`` and
``on_action``::

    from abg import Action, Bot, Direction, GameState, Path, Unit, UnitCode


    class MyBot(Bot):
        def choose_units(self) -> list[UnitCode]:
            return [UnitCode.TH, UnitCode.TW, UnitCode.LA]

        def on_action(self, state: GameState, unit: Unit) -> Action:
            path: Path | None = state.shortest_path_to_goal(unit)
            if path is not None and path.next_direction is not None:
                return Action.move(path.next_direction)
            return Action.move(Direction.RIGHT)


    if __name__ == "__main__":
        MyBot().run()

Only the standard library is used. The SDK owns ``stdout``; anything printed
by bot callbacks is redirected to ``stderr`` (which the judge captures, up to
64 KiB).
"""

from __future__ import annotations

from collections import deque
from contextlib import redirect_stdout
from dataclasses import dataclass
from enum import Enum
import sys
from typing import Iterable, Iterator, Sequence

__all__ = [
    "Action",
    "ActionKind",
    "BOARD_COLS",
    "BOARD_ROWS",
    "Bot",
    "Direction",
    "ExplosionMarker",
    "GOAL_POSITIONS",
    "GameState",
    "Path",
    "Position",
    "SPAWN_POSITIONS",
    "Side",
    "Unit",
    "UnitCode",
    "UnitName",
    "is_valid_position",
]

BOARD_COLS = 13
BOARD_ROWS = 7


class Side(str, Enum):
    BLUE = "b"
    RED = "r"

    @classmethod
    def parse(cls, value: Side | str) -> Side:
        if isinstance(value, cls):
            return value
        if isinstance(value, str):
            normalized = value.strip().lower()
            for side in cls:
                if side.value == normalized:
                    return side
        raise ValueError(f"invalid side: {value!r}")


class UnitCode(str, Enum):
    """Three unit codes a bot chooses during initialization."""

    TH = "th"
    TW = "tw"
    LA = "la"
    PU = "pu"
    TA = "ta"
    MA = "ma"

    @classmethod
    def parse(cls, value: UnitCode | str) -> UnitCode:
        if isinstance(value, cls):
            return value
        if isinstance(value, str):
            normalized = value.strip().lower()
            for unit_code in cls:
                if unit_code.value == normalized:
                    return unit_code
        raise ValueError(f"invalid unit code: {value!r}")


class UnitName(str, Enum):
    """Unit names that appear on the board and in requests."""

    TH = "th"
    TW0 = "tw0"
    TW1 = "tw1"
    LA = "la"
    PU = "pu"
    TA = "ta"
    MA = "ma"

    @classmethod
    def parse(cls, value: UnitName | str) -> UnitName:
        if isinstance(value, cls):
            return value
        if isinstance(value, str):
            normalized = value.strip().lower()
            for unit_name in cls:
                if unit_name.value == normalized:
                    return unit_name
        raise ValueError(f"invalid unit name: {value!r}")


class Direction(str, Enum):
    UP = "up"
    DOWN = "down"
    LEFT = "left"
    RIGHT = "right"

    @property
    def delta_x(self) -> int:
        if self is Direction.LEFT:
            return -1
        if self is Direction.RIGHT:
            return 1
        return 0

    @property
    def delta_y(self) -> int:
        if self is Direction.UP:
            return -1
        if self is Direction.DOWN:
            return 1
        return 0

    def opposite(self) -> Direction:
        if self is Direction.UP:
            return Direction.DOWN
        if self is Direction.DOWN:
            return Direction.UP
        if self is Direction.LEFT:
            return Direction.RIGHT
        return Direction.LEFT

    def apply(self, position: Position) -> Position:
        return Position(
            x=position.x + self.delta_x,
            y=position.y + self.delta_y,
        )

    @classmethod
    def parse(cls, value: Direction | str) -> Direction:
        if isinstance(value, cls):
            return value
        if isinstance(value, str):
            normalized = value.strip().lower()
            for direction in cls:
                if direction.value == normalized:
                    return direction
        raise ValueError(f"invalid direction: {value!r}")


class ActionKind(str, Enum):
    MOVE = "move"
    ATTACK = "attack"
    PUSH = "push"
    PULL = "pull"
    EXPLOSION = "explosion"
    PASS = "pass"


@dataclass(frozen=True, order=True)
class Position:
    x: int
    y: int

    def moved(self, direction: Direction | str) -> Position:
        return Direction.parse(direction).apply(self)

    def is_valid(self) -> bool:
        return is_valid_position(self)

    def direction_to(self, other: Position) -> Direction | None:
        for direction in Direction:
            if direction.delta_x == other.x - self.x and direction.delta_y == other.y - self.y:
                return direction
        return None


GOAL_POSITIONS = frozenset(
    {Position(12, 2), Position(12, 3), Position(12, 4)}
)
SPAWN_POSITIONS = frozenset({Position(0, 2), Position(0, 3), Position(0, 4)})

_ALLOWED_ACTIONS_BY_UNIT = {
    UnitName.TH: frozenset({ActionKind.MOVE, ActionKind.PASS}),
    UnitName.TW0: frozenset({ActionKind.MOVE, ActionKind.ATTACK, ActionKind.PASS}),
    UnitName.TW1: frozenset({ActionKind.MOVE, ActionKind.ATTACK, ActionKind.PASS}),
    UnitName.LA: frozenset({ActionKind.MOVE, ActionKind.ATTACK, ActionKind.PASS}),
    UnitName.PU: frozenset(
        {ActionKind.MOVE, ActionKind.ATTACK, ActionKind.PULL, ActionKind.PASS}
    ),
    UnitName.TA: frozenset(
        {ActionKind.MOVE, ActionKind.ATTACK, ActionKind.PUSH, ActionKind.PASS}
    ),
    UnitName.MA: frozenset(
        {ActionKind.MOVE, ActionKind.ATTACK, ActionKind.EXPLOSION, ActionKind.PASS}
    ),
}


@dataclass(frozen=True)
class Action:
    kind: ActionKind
    direction: Direction | None = None
    position: Position | None = None

    def __post_init__(self) -> None:
        if not isinstance(self.kind, ActionKind):
            raise ValueError(f"invalid action kind: {self.kind!r}")

        if self.kind is ActionKind.PASS:
            if self.direction is not None:
                raise ValueError("pass does not take a direction")
            if self.position is not None:
                raise ValueError("pass does not take a position")
            return

        if self.kind is ActionKind.EXPLOSION:
            if self.direction is not None:
                raise ValueError("explosion does not take a direction")
            if not isinstance(self.position, Position):
                raise ValueError("explosion requires a Position")
            return

        if self.position is not None:
            raise ValueError(f"{self.kind.value} does not take a position")
        if self.direction is not None:
            object.__setattr__(self, "direction", Direction.parse(self.direction))
        if not isinstance(self.direction, Direction):
            raise ValueError(f"{self.kind.value} requires a Direction")

    @classmethod
    def move(cls, direction: Direction | str) -> Action:
        return cls(ActionKind.MOVE, direction=Direction.parse(direction))

    @classmethod
    def attack(cls, direction: Direction | str) -> Action:
        return cls(ActionKind.ATTACK, direction=Direction.parse(direction))

    @classmethod
    def push(cls, direction: Direction | str) -> Action:
        return cls(ActionKind.PUSH, direction=Direction.parse(direction))

    @classmethod
    def pull(cls, direction: Direction | str) -> Action:
        return cls(ActionKind.PULL, direction=Direction.parse(direction))

    @classmethod
    def explosion(cls, position: Position) -> Action:
        if not isinstance(position, Position):
            raise TypeError(
                f"explosion requires a Position, got {type(position).__name__}"
            )
        return cls(ActionKind.EXPLOSION, position=position)

    @classmethod
    def pass_(cls) -> Action:
        return cls(ActionKind.PASS)

    def to_command(self, unit_name: UnitName | str) -> str:
        parsed_unit_name = UnitName.parse(unit_name)
        allowed_actions = _ALLOWED_ACTIONS_BY_UNIT[parsed_unit_name]
        if self.kind not in allowed_actions:
            raise ValueError(
                f"unit {parsed_unit_name.value!r} cannot perform action {self.kind.value!r}"
            )

        if self.kind is ActionKind.PASS:
            return "pass"

        if self.kind is ActionKind.EXPLOSION:
            position = self.position
            if position is None:
                raise ValueError("explosion requires a Position")
            return f"explosion {position.x} {position.y}"

        direction = self.direction
        if direction is None:
            raise ValueError(f"{self.kind.value} requires a Direction")
        return f"{self.kind.value} {direction.value}"


@dataclass(frozen=True)
class ExplosionMarker:
    side: Side
    remaining_turns: int


@dataclass(frozen=True)
class Unit:
    name: UnitName
    side: Side
    hp: int
    position: Position
    is_mine: bool

    @property
    def x(self) -> int:
        return self.position.x

    @property
    def y(self) -> int:
        return self.position.y

    @property
    def is_enemy(self) -> bool:
        return not self.is_mine


@dataclass(frozen=True)
class Path:
    origin: Position
    steps: tuple[Position, ...]

    def __post_init__(self) -> None:
        object.__setattr__(self, "steps", tuple(self.steps))

    @property
    def next_step(self) -> Position | None:
        if not self.steps:
            return None
        return self.steps[0]

    @property
    def next_direction(self) -> Direction | None:
        next_step = self.next_step
        if next_step is None:
            return None
        return self.origin.direction_to(next_step)

    @property
    def destination(self) -> Position | None:
        if not self.steps:
            return None
        return self.steps[-1]

    @property
    def length(self) -> int:
        return len(self.steps)

    def __len__(self) -> int:
        return len(self.steps)

    def __iter__(self) -> Iterator[Position]:
        return iter(self.steps)


class GameState:
    def __init__(self, my_side: Side | str, rows: Sequence[Sequence[str]]) -> None:
        self.my_side = Side.parse(my_side)
        if len(rows) != BOARD_ROWS:
            raise ValueError(f"expected {BOARD_ROWS} board rows, got {len(rows)}")

        self._units: list[Unit] = []
        self._units_by_position: dict[Position, Unit] = {}
        self._markers_by_position: dict[Position, tuple[ExplosionMarker, ...]] = {}

        for y, row in enumerate(rows):
            if len(row) != BOARD_COLS:
                raise ValueError(
                    f"expected {BOARD_COLS} cells in row {y}, got {len(row)}"
                )
            for x, cell_text in enumerate(row):
                self._parse_cell(Position(x, y), cell_text)

    @property
    def width(self) -> int:
        return BOARD_COLS

    @property
    def height(self) -> int:
        return BOARD_ROWS

    def units(self) -> list[Unit]:
        return list(self._units)

    def my_units(self) -> list[Unit]:
        return [unit for unit in self._units if unit.is_mine]

    def enemy_units(self) -> list[Unit]:
        return [unit for unit in self._units if unit.is_enemy]

    def unit_at(self, position: Position) -> Unit | None:
        return self._units_by_position.get(position)

    def my_unit(self, name: UnitName | str) -> Unit | None:
        parsed_name = UnitName.parse(name)
        for unit in self._units:
            if unit.is_mine and unit.name is parsed_name:
                return unit
        return None

    def enemy_unit(self, name: UnitName | str) -> Unit | None:
        parsed_name = UnitName.parse(name)
        for unit in self._units:
            if unit.is_enemy and unit.name is parsed_name:
                return unit
        return None

    def explosion_markers_at(
        self, position: Position
    ) -> tuple[ExplosionMarker, ...]:
        return self._markers_by_position.get(position, ())

    def is_valid_position(self, position: Position) -> bool:
        return is_valid_position(position)

    def can_move(self, unit: Unit, direction: Direction | str) -> bool:
        target = unit.position.moved(direction)
        if not target.is_valid():
            return False
        return self.unit_at(target) is None

    def first_unit_in_direction(
        self,
        origin: Unit | Position,
        direction: Direction | str,
        min_distance: int = 1,
        max_distance: int = 1,
    ) -> Unit | None:
        origin_position = _resolve_position(origin)
        parsed_direction = Direction.parse(direction)
        if min_distance < 1 or max_distance < min_distance:
            raise ValueError(
                f"invalid distance range: {min_distance}..{max_distance}"
            )

        for distance in range(min_distance, max_distance + 1):
            position = Position(
                x=origin_position.x + parsed_direction.delta_x * distance,
                y=origin_position.y + parsed_direction.delta_y * distance,
            )
            if not position.is_valid():
                break
            unit = self.unit_at(position)
            if unit is not None:
                return unit
        return None

    def attack_targets(self, unit: Unit, direction: Direction | str) -> list[Unit]:
        parsed_direction = Direction.parse(direction)
        dx = parsed_direction.delta_x
        dy = parsed_direction.delta_y
        positions: list[Position]

        if unit.name is UnitName.LA:
            perpendicular_x, perpendicular_y = dy, -dx
            center = Position(unit.x + dx, unit.y + dy)
            positions = [
                center,
                Position(unit.x + 2 * dx, unit.y + 2 * dy),
                Position(
                    center.x + perpendicular_x,
                    center.y + perpendicular_y,
                ),
                Position(
                    center.x - perpendicular_x,
                    center.y - perpendicular_y,
                ),
            ]
        else:
            positions = [Position(unit.x + dx, unit.y + dy)]

        targets: list[Unit] = []
        for position in positions:
            if not position.is_valid():
                continue
            target = self.unit_at(position)
            if target is not None:
                targets.append(target)
        return targets

    def explosion_cells(self, center: Position) -> list[Position]:
        cells: list[Position] = []
        for offset_y in range(-1, 2):
            for offset_x in range(-1, 2):
                cell = Position(center.x + offset_x, center.y + offset_y)
                if cell.is_valid():
                    cells.append(cell)
        return cells

    def explosion_targets(self, center: Position) -> list[Unit]:
        targets: list[Unit] = []
        for cell in self.explosion_cells(center):
            unit = self.unit_at(cell)
            if unit is not None:
                targets.append(unit)
        return targets

    def find_path(
        self,
        start: Unit | Position,
        goals: Iterable[Unit | Position],
    ) -> Path | None:
        start_position = _resolve_position(start)
        goal_positions = {_resolve_position(goal) for goal in goals}
        if start_position in goal_positions:
            return Path(origin=start_position, steps=())

        came_from: dict[Position, Position | None] = {start_position: None}
        queue: deque[Position] = deque([start_position])

        while queue:
            current = queue.popleft()
            for direction in Direction:
                next_position = direction.apply(current)
                if next_position in came_from:
                    continue
                if not next_position.is_valid():
                    continue
                if self.unit_at(next_position) is not None:
                    continue

                came_from[next_position] = current
                if next_position in goal_positions:
                    return Path(
                        origin=start_position,
                        steps=tuple(_reconstruct_path(came_from, next_position)),
                    )
                queue.append(next_position)

        return None

    def shortest_path_to_goal(self, start: Unit | Position) -> Path | None:
        return self.find_path(start, GOAL_POSITIONS)

    def _parse_cell(self, position: Position, cell_text: str) -> None:
        segments = cell_text.split("|")
        base = segments[0]

        if base != "#":
            parts = base.split("_")
            if len(parts) != 3:
                raise ValueError(
                    f"invalid cell text at {position}: {cell_text!r}"
                )
            name_text, side_text, hp_text = parts
            unit_name = UnitName.parse(name_text)
            side = Side.parse(side_text)
            unit = Unit(
                name=unit_name,
                side=side,
                hp=int(hp_text),
                position=position,
                is_mine=side is self.my_side,
            )
            self._units.append(unit)
            self._units_by_position[position] = unit

        markers: list[ExplosionMarker] = []
        for segment in segments[1:]:
            marker_parts = segment.split("_")
            if len(marker_parts) != 3 or marker_parts[0] != "e":
                raise ValueError(
                    f"invalid spell marker at {position}: {cell_text!r}"
                )
            markers.append(
                ExplosionMarker(
                    side=Side.parse(marker_parts[1]),
                    remaining_turns=int(marker_parts[2]),
                )
            )
        if markers:
            self._markers_by_position[position] = tuple(markers)


class Bot:
    def choose_units(self) -> Sequence[UnitCode | str]:
        raise NotImplementedError("choose_units() must return 3 unit codes")

    def on_action(self, state: GameState, unit: Unit) -> Action:
        raise NotImplementedError("on_action() must return an Action")

    def log(self, *values: object) -> None:
        print(*values, file=sys.stderr)

    def run(self) -> None:
        protocol_output = sys.stdout

        init_line = sys.stdin.readline()
        if init_line == "":
            return
        my_side = _parse_init_request(init_line.strip())

        with redirect_stdout(sys.stderr):
            selected_units = [
                UnitCode.parse(unit) for unit in self.choose_units()
            ]
        _validate_unit_selection(selected_units)

        protocol_output.write(
            " ".join(unit_code.value for unit_code in selected_units) + "\n"
        )
        protocol_output.flush()

        while True:
            request_line = sys.stdin.readline()
            if request_line == "":
                return
            requested_name = _parse_requested_unit(request_line.strip())

            board_rows: list[list[str]] = []
            for _ in range(BOARD_ROWS):
                board_line = sys.stdin.readline()
                if board_line == "":
                    return
                board_rows.append(board_line.split())

            state = GameState(my_side, board_rows)
            requested_unit = state.my_unit(requested_name)
            if requested_unit is None:
                raise ValueError(
                    f"requested unit {requested_name.value!r} was not found on the board"
                )

            with redirect_stdout(sys.stderr):
                action = self.on_action(state, requested_unit)
            if not isinstance(action, Action):
                raise TypeError(
                    f"on_action() must return Action, got {type(action).__name__}"
                )

            command = action.to_command(requested_unit.name)
            protocol_output.write(command + "\n")
            protocol_output.flush()


def is_valid_position(position: Position) -> bool:
    if position.x < 0 or position.x >= BOARD_COLS:
        return False
    if position.y < 0 or position.y >= BOARD_ROWS:
        return False
    if position.x == 0 or position.x == BOARD_COLS - 1:
        return 2 <= position.y <= 4
    return True


def _resolve_position(origin: Unit | Position) -> Position:
    if isinstance(origin, Unit):
        return origin.position
    if isinstance(origin, Position):
        return origin
    raise TypeError(f"expected Unit or Position, got {type(origin).__name__}")


def _reconstruct_path(
    came_from: dict[Position, Position | None],
    goal: Position,
) -> list[Position]:
    path: list[Position] = []
    current: Position | None = goal
    while current is not None:
        path.append(current)
        current = came_from[current]
    path.reverse()
    return path[1:]


def _validate_unit_selection(selected_units: Sequence[UnitCode]) -> None:
    if len(selected_units) != 3:
        raise ValueError(
            f"choose_units() must return exactly 3 unit codes, got {len(selected_units)}"
        )
    if len(set(selected_units)) != 3:
        raise ValueError(
            f"choose_units() returned duplicate units: {[unit.value for unit in selected_units]!r}"
        )


def _parse_init_request(init_request: str) -> Side:
    parts = init_request.split()
    if len(parts) != 2 or parts[0] != "init":
        raise ValueError(f"expected init request, got {init_request!r}")
    return Side.parse(parts[1])


def _parse_requested_unit(requested_unit: str) -> UnitName:
    return UnitName.parse(requested_unit)
