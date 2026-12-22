import heapq
import io
import sys
import unittest
from typing import cast
from unittest import mock

import abg
from abg import (
    Action,
    ActionKind,
    Bot,
    Direction,
    ExplosionMarker,
    GameState,
    Path,
    Position,
    Side,
    Unit,
    UnitCode,
    UnitName,
)


def make_rows(overrides=None):
    rows = [["#"] * abg.BOARD_COLS for _ in range(abg.BOARD_ROWS)]
    if overrides:
        for position, cell_text in overrides.items():
            rows[position.y][position.x] = cell_text
    return rows


def require_unit(unit: Unit | None) -> Unit:
    if unit is None:
        raise AssertionError("expected unit to exist")
    return unit


def require_path(path: Path | None) -> Path:
    if path is None:
        raise AssertionError("expected path to exist")
    return path


class DirectionTest(unittest.TestCase):
    def test_offsets_and_opposite(self):
        self.assertEqual(Direction.UP.delta_x, 0)
        self.assertEqual(Direction.UP.delta_y, -1)
        self.assertEqual(Direction.DOWN.delta_y, 1)
        self.assertEqual(Direction.LEFT.delta_x, -1)
        self.assertEqual(Direction.RIGHT.delta_x, 1)
        self.assertEqual(Direction.UP.opposite(), Direction.DOWN)
        self.assertEqual(Direction.LEFT.opposite(), Direction.RIGHT)

    def test_apply_moves_position(self):
        origin = Position(3, 3)
        self.assertEqual(Direction.UP.apply(origin), Position(3, 2))
        self.assertEqual(origin.moved(Direction.RIGHT), Position(4, 3))

    def test_parse_accepts_enum_and_string(self):
        self.assertEqual(Direction.parse(Direction.UP), Direction.UP)
        self.assertEqual(Direction.parse(" Right "), Direction.RIGHT)

    def test_parse_rejects_invalid_value(self):
        with self.assertRaises(ValueError):
            Direction.parse("north")


class PositionTest(unittest.TestCase):
    def test_direction_to_adjacent_position(self):
        origin = Position(3, 3)
        self.assertEqual(origin.direction_to(Position(3, 4)), Direction.DOWN)
        self.assertIsNone(origin.direction_to(Position(5, 5)))

    def test_is_valid_handles_corners(self):
        self.assertTrue(Position(0, 2).is_valid())
        self.assertFalse(Position(0, 1).is_valid())
        self.assertFalse(Position(12, 5).is_valid())
        self.assertTrue(Position(6, 0).is_valid())

    def test_is_orderable_and_usable_in_heapq(self):
        self.assertLess(Position(1, 2), Position(2, 0))
        heap = [Position(2, 0), Position(1, 2), Position(1, 1)]
        heapq.heapify(heap)
        self.assertEqual(
            [heapq.heappop(heap) for _ in range(len(heap))],
            [Position(1, 1), Position(1, 2), Position(2, 0)],
        )


class ActionTest(unittest.TestCase):
    def test_serializes_commands(self):
        self.assertEqual(
            Action.move(Direction.RIGHT).to_command(UnitName.TH), "move right"
        )
        self.assertEqual(
            Action.attack("up").to_command(UnitName.LA), "attack up"
        )
        self.assertEqual(
            Action.push(Direction.LEFT).to_command(UnitName.TA), "push left"
        )
        self.assertEqual(
            Action.pull(Direction.DOWN).to_command(UnitName.PU), "pull down"
        )
        self.assertEqual(
            Action.explosion(Position(12, 3)).to_command(UnitName.MA),
            "explosion 12 3",
        )
        for unit_name in UnitName:
            self.assertEqual(Action.pass_().to_command(unit_name), "pass")

    def test_rejects_invalid_pass_arguments(self):
        with self.assertRaises(ValueError):
            Action(ActionKind.PASS, direction=Direction.UP)
        with self.assertRaises(ValueError):
            Action(ActionKind.PASS, position=Position(0, 2))

    def test_rejects_action_not_allowed_for_unit(self):
        with self.assertRaises(ValueError):
            Action.attack(Direction.UP).to_command(UnitName.TH)
        with self.assertRaises(ValueError):
            Action.explosion(Position(1, 1)).to_command(UnitName.LA)
        with self.assertRaises(ValueError):
            Action.pull(Direction.UP).to_command(UnitName.TA)

    def test_rejects_invalid_explosion_arguments(self):
        with self.assertRaises(TypeError):
            Action.explosion(cast(Position, (12, 3)))


class GameStateTest(unittest.TestCase):
    def test_parses_units_and_explosion_markers(self):
        rows = make_rows(
            {
                Position(0, 2): "th_b_3",
                Position(12, 3): "la_r_2|e_b_2|e_r_1",
                Position(6, 6): "#|e_b_2",
            }
        )
        state = GameState(Side.BLUE, rows)

        self.assertEqual(len(state.my_units()), 1)
        self.assertEqual(len(state.enemy_units()), 1)
        my_th = require_unit(state.my_unit(UnitName.TH))
        self.assertEqual(
            my_th,
            Unit(
                name=UnitName.TH,
                side=Side.BLUE,
                hp=3,
                position=Position(0, 2),
                is_mine=True,
            ),
        )
        self.assertTrue(my_th.is_mine)
        self.assertFalse(my_th.is_enemy)
        self.assertEqual(
            state.explosion_markers_at(Position(12, 3)),
            (ExplosionMarker(Side.BLUE, 2), ExplosionMarker(Side.RED, 1)),
        )
        self.assertEqual(
            state.explosion_markers_at(Position(6, 6)),
            (ExplosionMarker(Side.BLUE, 2),),
        )
        self.assertEqual(state.explosion_markers_at(Position(1, 1)), ())

    def test_marks_enemy_units_when_red(self):
        rows = make_rows(
            {
                Position(12, 2): "th_b_3",
                Position(0, 2): "th_r_3",
            }
        )
        state = GameState("r", rows)
        self.assertTrue(require_unit(state.unit_at(Position(0, 2))).is_mine)
        self.assertTrue(require_unit(state.unit_at(Position(12, 2))).is_enemy)

    def test_rejects_malformed_board(self):
        with self.assertRaises(ValueError):
            GameState(Side.BLUE, make_rows()[:6])
        with self.assertRaises(ValueError):
            GameState("x", make_rows())

    def test_can_move_respects_bounds_corners_and_occupancy(self):
        rows = make_rows(
            {
                Position(1, 1): "tw0_b_3",
                Position(1, 2): "th_b_3",
            }
        )
        state = GameState(Side.BLUE, rows)
        unit = require_unit(state.my_unit(UnitName.TW0))

        self.assertFalse(state.can_move(unit, Direction.LEFT))
        self.assertFalse(state.can_move(unit, Direction.DOWN))
        self.assertTrue(state.can_move(unit, Direction.UP))

    def test_first_unit_in_direction_for_pull(self):
        rows = make_rows(
            {
                Position(0, 3): "pu_b_3",
                Position(3, 3): "la_r_3",
                Position(4, 3): "th_r_3",
            }
        )
        state = GameState(Side.BLUE, rows)
        caster = require_unit(state.my_unit(UnitName.PU))

        target = state.first_unit_in_direction(caster, Direction.RIGHT, 2, 3)
        self.assertEqual(target, state.enemy_unit(UnitName.LA))
        self.assertIsNone(
            state.first_unit_in_direction(
                Position(0, 0), Direction.RIGHT, min_distance=2, max_distance=3
            )
        )

    def test_attack_targets_la_cross(self):
        rows = make_rows(
            {
                Position(6, 3): "la_b_3",
                Position(7, 3): "th_r_3",
                Position(8, 3): "tw0_r_3",
                Position(7, 2): "pu_r_3",
                Position(7, 4): "ta_r_3",
            }
        )
        state = GameState(Side.BLUE, rows)
        la = require_unit(state.my_unit(UnitName.LA))
        target_names = {
            unit.name for unit in state.attack_targets(la, Direction.RIGHT)
        }
        self.assertEqual(
            target_names,
            {UnitName.TH, UnitName.TW0, UnitName.PU, UnitName.TA},
        )

    def test_attack_targets_default_unit_hits_only_adjacent_cell(self):
        rows = make_rows(
            {
                Position(6, 3): "tw0_b_3",
                Position(7, 3): "th_r_3",
                Position(8, 3): "ta_r_3",
            }
        )
        state = GameState(Side.BLUE, rows)
        unit = require_unit(state.my_unit(UnitName.TW0))
        targets = state.attack_targets(unit, Direction.RIGHT)
        self.assertEqual(targets, [state.enemy_unit(UnitName.TH)])

    def test_explosion_cells_and_targets(self):
        rows = make_rows(
            {
                Position(0, 3): "ma_b_3",
                Position(11, 4): "ta_r_3",
            }
        )
        state = GameState(Side.BLUE, rows)
        center = Position(12, 4)
        cells = state.explosion_cells(center)
        self.assertNotIn(Position(13, 4), cells)
        self.assertNotIn(Position(12, 5), cells)
        self.assertIn(Position(11, 3), cells)
        self.assertEqual(
            state.explosion_targets(center), [state.enemy_unit(UnitName.TA)]
        )

    def test_find_path_avoids_units(self):
        rows = make_rows(
            {
                Position(0, 3): "th_b_3",
                Position(1, 3): "th_r_3",
                Position(2, 3): "th_r_3",
                Position(3, 3): "th_r_3",
                Position(4, 3): "th_r_3",
            }
        )
        state = GameState(Side.BLUE, rows)
        unit = require_unit(state.my_unit(UnitName.TH))
        path = require_path(state.find_path(unit, [Position(6, 3)]))
        self.assertEqual(path.destination, Position(6, 3))
        self.assertEqual(path.length, 8)
        self.assertEqual(path.next_step, Position(0, 2))

    def test_find_path_returns_none_when_goal_is_occupied(self):
        rows = make_rows(
            {
                Position(0, 3): "th_b_3",
                Position(2, 3): "th_r_3",
            }
        )
        state = GameState(Side.BLUE, rows)
        unit = require_unit(state.my_unit(UnitName.TH))
        path = state.find_path(unit, [Position(2, 3)])
        self.assertIsNone(path)

    def test_shortest_path_to_goal(self):
        state = GameState(
            Side.BLUE, make_rows({Position(0, 3): "th_b_3"})
        )
        unit = require_unit(state.my_unit(UnitName.TH))
        path = require_path(state.shortest_path_to_goal(unit))
        self.assertEqual(path.length, 12)
        self.assertIn(path.destination, abg.GOAL_POSITIONS)
        self.assertEqual(path.next_direction, Direction.RIGHT)

    def test_path_has_no_next_direction_at_goal(self):
        path = Path(origin=Position(12, 2), steps=())
        self.assertIsNone(path.next_step)
        self.assertIsNone(path.next_direction)
        self.assertIsNone(path.destination)


class BotRunTest(unittest.TestCase):
    def test_run_handshake_and_action_loop(self):
        board_lines = [
            " ".join(row) for row in make_rows({Position(0, 2): "th_b_3"})
        ]
        input_text = "init b\n" + "th\n" + "\n".join(board_lines) + "\n"
        captured_stdout = io.StringIO()
        captured_stderr = io.StringIO()
        bot = TestBot()

        with mock.patch.object(sys, "stdin", io.StringIO(input_text)), mock.patch.object(
            sys, "stdout", captured_stdout
        ), mock.patch.object(sys, "stderr", captured_stderr):
            bot.run()

        output_lines = captured_stdout.getvalue().splitlines()
        self.assertEqual(output_lines, ["th tw la", "move right"])
        self.assertEqual(captured_stderr.getvalue(), "debug from callback\n")


class TestBot(Bot):
    def choose_units(self):
        return [UnitCode.TH, UnitCode.TW, UnitCode.LA]

    def on_action(self, state, unit):
        print("debug from callback")
        if state.my_side is not Side.BLUE or unit.name is not UnitName.TH or not unit.is_mine:
            raise AssertionError("unexpected state or unit")
        return Action.move(Direction.RIGHT)


if __name__ == "__main__":
    unittest.main()
