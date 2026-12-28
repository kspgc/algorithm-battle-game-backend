"""Easy 基礎 Bot（th + tw + ta）

策略：
- 單純使用 BFS 往對手出生點推進
- 身旁有敵人時「偶爾」順手攻擊，不使用推人技能、不躲爆炸、不做威脅計算
"""

from __future__ import annotations

from abg import (
    Action,
    Bot,
    Direction,
    GameState,
    Unit,
    UnitCode,
    UnitName,
)

# BFS / 兜底移動偏好方向（往右優先）
MOVE_PRIORITY = (
    Direction.RIGHT,
    Direction.UP,
    Direction.DOWN,
    Direction.LEFT,
)


class EasyBot(Bot):
    def __init__(self) -> None:
        self._action_count = 0

    def choose_units(self) -> list[UnitCode]:
        return [UnitCode.TH, UnitCode.TW, UnitCode.TA]

    def on_action(self, state: GameState, unit: Unit) -> Action:
        self._action_count += 1

        # 非 th 單位在相鄰有敵人時，偶爾（約一半機率）順手攻擊
        if unit.name is not UnitName.TH and self._action_count % 2 == 0:
            for direction in MOVE_PRIORITY:
                targets = state.attack_targets(unit, direction)
                if any(target.is_enemy for target in targets):
                    return Action.attack(direction)

        # 純 BFS 直衝對手出生點
        path = state.shortest_path_to_goal(unit)
        if path is not None and path.next_direction is not None:
            return Action.move(path.next_direction)

        # 路線暫時被堵住時，試著往最近敵人旁移動
        enemy_adjacent = []
        for enemy in state.enemy_units():
            for direction in MOVE_PRIORITY:
                pos = enemy.position.moved(direction)
                if pos.is_valid() and state.unit_at(pos) is None:
                    enemy_adjacent.append(pos)
        if enemy_adjacent:
            chase_path = state.find_path(unit, enemy_adjacent)
            if chase_path is not None and chase_path.next_direction is not None:
                return Action.move(chase_path.next_direction)

        # 最後兜底：找任一合法空位移動，否則 pass
        for direction in MOVE_PRIORITY:
            if state.can_move(unit, direction):
                return Action.move(direction)
        return Action.pass_()


if __name__ == "__main__":
    EasyBot().run()
