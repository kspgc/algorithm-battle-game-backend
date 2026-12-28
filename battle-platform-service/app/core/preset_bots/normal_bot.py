"""Normal 進階 Bot（th + la + pu）

策略：
- 看懂 explosion 倒數預警並主動閃避（remaining_turns == 1 緊急閃避）
- 嚴格避開誤傷隊友（la 十字攻擊、pu 拉人都不傷／不亂拉隊友）
- 依敵人距離在「進攻」與「防守」模式間切換
"""

from __future__ import annotations

from collections import deque
from typing import Iterable

from abg import (
    Action,
    Bot,
    Direction,
    GOAL_POSITIONS,
    GameState,
    Path,
    Position,
    SPAWN_POSITIONS,
    Unit,
    UnitCode,
    UnitName,
)

DIRECTIONS = (
    Direction.RIGHT,
    Direction.UP,
    Direction.DOWN,
    Direction.LEFT,
)
DEFEND_DIRECTIONS = (
    Direction.LEFT,
    Direction.UP,
    Direction.DOWN,
    Direction.RIGHT,
)

DEFENSE_TRIGGER_X = 5
DEFENSE_POSITIONS_LA = (
    Position(1, 3),
    Position(0, 3),
    Position(1, 2),
    Position(1, 4),
    Position(2, 3),
)
DEFENSE_POSITIONS_PU = (
    Position(2, 3),
    Position(2, 2),
    Position(2, 4),
    Position(1, 2),
    Position(1, 4),
)


def manhattan(a: Position, b: Position) -> int:
    return abs(a.x - b.x) + abs(a.y - b.y)


def min_explosion_turns(state: GameState, pos: Position) -> int | None:
    """回傳該格最快引爆的剩餘回合數；若無預警回傳 None。"""
    markers = state.explosion_markers_at(pos)
    if not markers:
        return None
    return min(marker.remaining_turns for marker in markers)


def danger_level(state: GameState, pos: Position) -> int:
    """0=安全，1=2回合後引爆，2=1回合內緊急引爆。"""
    turns = min_explosion_turns(state, pos)
    if turns is None:
        return 0
    return 2 if turns <= 1 else 1


def safe_bfs(
    state: GameState,
    start: Position,
    goals: Iterable[Position],
    max_danger: int = 0,
    directions: tuple[Direction, ...] = DIRECTIONS,
) -> Path | None:
    """避開其他單位與高風險爆炸格的 BFS 尋路。"""
    goal_set = set(goals)
    if start in goal_set:
        return Path(origin=start, steps=())

    came_from: dict[Position, Position | None] = {start: None}
    queue: deque[Position] = deque([start])

    while queue:
        current = queue.popleft()
        for direction in directions:
            nxt = current.moved(direction)
            if nxt in came_from or not nxt.is_valid():
                continue
            if state.unit_at(nxt) is not None:
                continue
            if danger_level(state, nxt) > max_danger:
                continue

            came_from[nxt] = current
            if nxt in goal_set:
                steps: list[Position] = []
                node: Position | None = nxt
                while node is not None:
                    steps.append(node)
                    node = came_from[node]
                steps.reverse()
                return Path(origin=start, steps=tuple(steps[1:]))
            queue.append(nxt)
    return None


def find_best_path(
    state: GameState,
    start: Position,
    goals: Iterable[Position],
    directions: tuple[Direction, ...] = DIRECTIONS,
) -> Path | None:
    """依序嘗試：完全避開爆炸 -> 僅避開 1 回合內爆炸 -> 不限爆炸。"""
    goal_list = list(goals)
    for max_danger in (0, 1, 2):
        path = safe_bfs(state, start, goal_list, max_danger=max_danger, directions=directions)
        if path is not None:
            return path
    return None


def pick_escape_move(
    state: GameState,
    unit: Unit,
    prefer_right: bool = True,
) -> Direction | None:
    """當角色站在爆炸預警格上時，挑選最安全的鄰近空位逃離。"""
    cur_danger = danger_level(state, unit.position)
    order = DIRECTIONS if prefer_right else DEFEND_DIRECTIONS
    best_dir: Direction | None = None
    best_score: tuple[int, int, int] | None = None

    for idx, direction in enumerate(order):
        if not state.can_move(unit, direction):
            continue
        nxt = unit.position.moved(direction)
        nxt_danger = danger_level(state, nxt)
        if nxt_danger >= cur_danger:
            continue

        # 避免逃進敵方直接貼臉攻擊格（除非沒別的選擇）
        adj_enemies = sum(
            1
            for enemy in state.enemy_units()
            if manhattan(nxt, enemy.position) == 1 and enemy.name is not UnitName.TH
        )
        # 分數越小越好：危險等級低 > 相鄰敵人少 > 偏好方向靠前
        score = (nxt_danger, adj_enemies, idx)
        if best_score is None or score < best_score:
            best_score = score
            best_dir = direction

    return best_dir


def is_safe_move(state: GameState, unit: Unit, direction: Direction) -> bool:
    if not state.can_move(unit, direction):
        return False
    nxt = unit.position.moved(direction)
    return danger_level(state, nxt) <= danger_level(state, unit.position)


def safe_la_attack_dir(state: GameState, unit: Unit) -> Direction | None:
    """尋找能打到最多敵人、且完全不誤傷隊友的 la 十字攻擊方向。"""
    best_dir: Direction | None = None
    best_score = (0, 0)  # (擊殺數, 命中敵人數)

    for direction in DIRECTIONS:
        targets = state.attack_targets(unit, direction)
        if any(t.is_mine for t in targets):
            continue
        enemies = [t for t in targets if t.is_enemy]
        if not enemies:
            continue
        kills = sum(1 for e in enemies if e.hp <= 1)
        score = (kills, len(enemies))
        if score > best_score:
            best_score = score
            best_dir = direction

    return best_dir


def safe_attack_dir(state: GameState, unit: Unit) -> Direction | None:
    """一般單位（pu）尋找能攻擊敵人的方向，優先收掉殘血。"""
    best_dir: Direction | None = None
    best_hp = 999

    for direction in DIRECTIONS:
        targets = state.attack_targets(unit, direction)
        enemies = [t for t in targets if t.is_enemy]
        if enemies and enemies[0].hp < best_hp:
            best_hp = enemies[0].hp
            best_dir = direction

    return best_dir


def safe_pull_dir(state: GameState, unit: Unit, defending: bool) -> Direction | None:
    """判斷 pu 是否有值得拉的敵方目標（不拉隊友，且不把滿血敵人白白拉進我方家門）。"""
    best_dir: Direction | None = None
    best_score = -1

    for direction in DIRECTIONS:
        # pull 必須面前第 1 格為空，目標才能拉過來
        front = unit.position.moved(direction)
        if not front.is_valid() or state.unit_at(front) is not None:
            continue

        target = state.first_unit_in_direction(unit, direction, 2, 3)
        if target is None or not target.is_enemy:
            continue

        # 避免把敵人拉到自家空門附近送頭（除非拉過去會進爆炸或敵人已殘血）
        dest_danger = danger_level(state, front)
        if defending and front in SPAWN_POSITIONS and target.hp > 1 and dest_danger == 0:
            continue
        if (
            direction is Direction.RIGHT
            and unit.x <= 1
            and target.name is UnitName.TH
            and dest_danger == 0
            and target.hp > 1
        ):
            continue

        score = 1
        if target.name is UnitName.MA:
            score += 4  # 順手拉走敵方 ma 可中斷詠唱
        elif target.name is UnitName.TH:
            score += 3
        elif target.name is UnitName.LA:
            score += 2
        if dest_danger >= 1:
            score += 4  # 把敵人拉進即將引爆的區域
        if target.hp <= 1:
            score += 2
        if direction is Direction.LEFT:
            score += 2  # 把入侵我方門線的敵人往回拉離出生點

        if score > best_score:
            best_score = score
            best_dir = direction

    return best_dir


class NormalBot(Bot):
    def choose_units(self) -> list[UnitCode]:
        return [UnitCode.TH, UnitCode.LA, UnitCode.PU]

    def on_action(self, state: GameState, unit: Unit) -> Action:
        enemies = state.enemy_units()
        if not enemies:
            # 敵方全滅：全員避開爆炸直衝終點
            return self._move_to_goals(state, unit, prefer_right=True)

        # 若這一步能直接走進終點獲勝，立刻拿下
        win_dir = self._instant_win_dir(state, unit)
        if win_dir is not None:
            return Action.move(win_dir)

        min_enemy_x = min(e.x for e in enemies)
        min_spawn_dist = min(
            manhattan(e.position, spawn) for e in enemies for spawn in SPAWN_POSITIONS
        )
        enemy_th = state.enemy_unit(UnitName.TH)
        th_near = enemy_th is not None and enemy_th.x <= 8
        defending = min_enemy_x <= DEFENSE_TRIGGER_X or min_spawn_dist <= 4 or th_near

        cur_danger = danger_level(state, unit.position)
        if cur_danger >= 2:
            escape = pick_escape_move(state, unit, prefer_right=not defending)
            if escape is not None:
                return Action.move(escape)

        # 依角色決定攻守行為
        if unit.name is UnitName.TH:
            return self._decide_th(state, unit, enemies, defending, cur_danger)
        if unit.name is UnitName.LA:
            return self._decide_la(state, unit, enemies, defending, cur_danger)
        if unit.name is UnitName.PU:
            return self._decide_pu(state, unit, enemies, defending, cur_danger)

        return Action.pass_()

    def _instant_win_dir(self, state: GameState, unit: Unit) -> Direction | None:
        for direction in DIRECTIONS:
            if state.can_move(unit, direction) and unit.position.moved(direction) in GOAL_POSITIONS:
                return direction
        return None

    def _move_to_goals(self, state: GameState, unit: Unit, prefer_right: bool) -> Action:
        order = DIRECTIONS if prefer_right else DEFEND_DIRECTIONS
        path = find_best_path(state, unit.position, GOAL_POSITIONS, directions=order)
        if path is not None and path.next_direction is not None:
            return Action.move(path.next_direction)
        return self._fallback_safe_move(state, unit, prefer_right=prefer_right)

    def _move_toward(
        self,
        state: GameState,
        unit: Unit,
        targets: Iterable[Position],
        prefer_right: bool,
    ) -> Action | None:
        order = DIRECTIONS if prefer_right else DEFEND_DIRECTIONS
        target_list = [p for p in targets if p.is_valid()]
        if not target_list:
            return None
        if unit.position in target_list:
            return None
        path = find_best_path(state, unit.position, target_list, directions=order)
        if path is not None and path.next_direction is not None:
            if is_safe_move(state, unit, path.next_direction):
                return Action.move(path.next_direction)
        return None

    def _fallback_safe_move(
        self, state: GameState, unit: Unit, prefer_right: bool = True
    ) -> Action:
        order = DIRECTIONS if prefer_right else DEFEND_DIRECTIONS
        cur_danger = danger_level(state, unit.position)
        for direction in order:
            if state.can_move(unit, direction):
                if danger_level(state, unit.position.moved(direction)) <= cur_danger:
                    return Action.move(direction)
        return Action.pass_()

    def _decide_th(
        self,
        state: GameState,
        unit: Unit,
        enemies: list[Unit],
        defending: bool,
        cur_danger: int,
    ) -> Action:
        # 2 回合預警也盡量先離開，避免被壓制
        if cur_danger >= 1:
            escape = pick_escape_move(state, unit, prefer_right=not defending)
            if escape is not None:
                return Action.move(escape)

        # 若敵人非常逼近家門且己方沒有其他單位在門前，且 th 離自家比離終點近時才回防
        closest_enemy = min(enemies, key=lambda e: e.x)
        allies_at_home = sum(
            1 for ally in state.my_units() if ally.name is not UnitName.TH and ally.x <= 2
        )
        if closest_enemy.x <= 4 and allies_at_home == 0 and unit.x <= 6:
            block_targets = [
                p for p in SPAWN_POSITIONS if p == unit.position or state.unit_at(p) is None
            ]
            # 優先卡在最接近敵人 y 座標的出生點
            block_targets.sort(key=lambda p: abs(p.y - closest_enemy.y))
            if unit.position in block_targets:
                return Action.pass_()
            move_action = self._move_toward(state, unit, block_targets[:1], prefer_right=False)
            if move_action is not None:
                return move_action

        # 否則選擇避開爆炸格與敵方近戰威脅的路線往目標推進
        safe_goals = [p for p in GOAL_POSITIONS if p == unit.position or state.unit_at(p) is None]
        if safe_goals:
            path = self._th_evasive_bfs(state, unit, safe_goals, enemies)
            if path is not None and path.next_direction is not None:
                return Action.move(path.next_direction)

        return self._move_to_goals(state, unit, prefer_right=True)

    def _th_evasive_bfs(
        self,
        state: GameState,
        unit: Unit,
        goals: list[Position],
        enemies: list[Unit],
    ) -> Path | None:
        """讓 th 同時避開爆炸格與敵人正前方的攻擊威脅區。"""
        threat: set[Position] = set()
        for enemy in enemies:
            if enemy.name is UnitName.TH:
                continue
            for direction in DIRECTIONS:
                adj = enemy.position.moved(direction)
                if adj.is_valid():
                    threat.add(adj)
                if enemy.name is UnitName.LA:
                    fwd = adj
                    far = enemy.position.moved(direction).moved(direction)
                    if far.is_valid():
                        threat.add(far)
                    dx, dy = direction.delta_x, direction.delta_y
                    for side_pos in (
                        Position(fwd.x + dy, fwd.y - dx),
                        Position(fwd.x - dy, fwd.y + dx),
                    ):
                        if side_pos.is_valid():
                            threat.add(side_pos)

        # 第一優先：避開所有爆炸與敵人攻擊區
        goal_set = set(goals)
        came_from: dict[Position, Position | None] = {unit.position: None}
        queue: deque[Position] = deque([unit.position])
        while queue:
            cur = queue.popleft()
            for direction in DIRECTIONS:
                nxt = cur.moved(direction)
                if nxt in came_from or not nxt.is_valid():
                    continue
                if state.unit_at(nxt) is not None:
                    continue
                if danger_level(state, nxt) > 0:
                    continue
                if nxt in threat and nxt not in goal_set:
                    continue
                came_from[nxt] = cur
                if nxt in goal_set:
                    steps: list[Position] = []
                    node: Position | None = nxt
                    while node is not None:
                        steps.append(node)
                        node = came_from[node]
                    steps.reverse()
                    return Path(origin=unit.position, steps=tuple(steps[1:]))
                queue.append(nxt)

        # 第二優先：只避開爆炸格
        return find_best_path(state, unit.position, goals, directions=DIRECTIONS)

    def _decide_la(
        self,
        state: GameState,
        unit: Unit,
        enemies: list[Unit],
        defending: bool,
        cur_danger: int,
    ) -> Action:
        # 1. 有不誤傷隊友的十字攻擊就優先攻擊
        atk_dir = safe_la_attack_dir(state, unit)
        if atk_dir is not None:
            return Action.attack(atk_dir)

        # 2. 若在 2 回合預警內，先閃出爆炸範圍
        if cur_danger >= 1:
            escape = pick_escape_move(state, unit, prefer_right=not defending)
            if escape is not None:
                return Action.move(escape)

        # 3. 防守模式：敵方逼近時優先封住出生點，否則回守家門中線位置
        if defending:
            enemy_th = state.enemy_unit(UnitName.TH)
            if enemy_th is not None and enemy_th.x <= 6:
                guard_spawns = sorted(
                    (p for p in SPAWN_POSITIONS if p == unit.position or state.unit_at(p) is None),
                    key=lambda p: abs(p.y - enemy_th.y),
                )
                if guard_spawns:
                    target_spawn = guard_spawns[0]
                    if unit.position == target_spawn:
                        return Action.pass_()
                    move_action = self._move_toward(
                        state, unit, [target_spawn], prefer_right=False
                    )
                    if move_action is not None:
                        return move_action
            if unit.position in DEFENSE_POSITIONS_LA:
                return Action.pass_()
            move_action = self._move_toward(
                state, unit, DEFENSE_POSITIONS_LA, prefer_right=False
            )
            if move_action is not None:
                return move_action
            return Action.pass_()

        # 4. 進攻模式：推進到敵人十字可打擊的位置
        target_spots = self._la_attack_spots(state, enemies)
        if target_spots:
            if unit.position in target_spots:
                return Action.pass_()
            move_action = self._move_toward(state, unit, target_spots, prefer_right=True)
            if move_action is not None:
                return move_action

        return self._move_to_goals(state, unit, prefer_right=True)

    def _la_attack_spots(self, state: GameState, enemies: list[Unit]) -> list[Position]:
        """找出可從 2 格內安全十字攻擊到敵人的空格。"""
        spots: set[Position] = set()
        for enemy in enemies:
            for direction in DIRECTIONS:
                dx, dy = direction.delta_x, direction.delta_y
                # 反向推算 la 可站立的 4 個相對偏移
                candidates = (
                    Position(enemy.x - dx, enemy.y - dy),
                    Position(enemy.x - 2 * dx, enemy.y - 2 * dy),
                    Position(enemy.x - dx - dy, enemy.y - dy + dx),
                    Position(enemy.x - dx + dy, enemy.y - dy - dx),
                )
                for pos in candidates:
                    if pos.is_valid() and state.unit_at(pos) is None and danger_level(state, pos) == 0:
                        spots.add(pos)
        return sorted(spots, key=lambda p: (p.x, abs(p.y - 3)))

    def _decide_pu(
        self,
        state: GameState,
        unit: Unit,
        enemies: list[Unit],
        defending: bool,
        cur_danger: int,
    ) -> Action:
        # 1. 有殘血或貼臉敵人可打就先攻擊
        atk_dir = safe_attack_dir(state, unit)
        if atk_dir is not None:
            return Action.attack(atk_dir)

        # 2. 有安全且有利的拉人目標就 pull
        pull_dir = safe_pull_dir(state, unit, defending=defending)
        if pull_dir is not None:
            return Action.pull(pull_dir)

        # 3. 2 回合預警先離開
        if cur_danger >= 1:
            escape = pick_escape_move(state, unit, prefer_right=not defending)
            if escape is not None:
                return Action.move(escape)

        # 4. 防守模式：退回我方陣線封門／攔截入侵者
        if defending:
            enemy_th = state.enemy_unit(UnitName.TH)
            if enemy_th is not None and enemy_th.x <= 6:
                guard_spawns = sorted(
                    (p for p in SPAWN_POSITIONS if p == unit.position or state.unit_at(p) is None),
                    key=lambda p: (abs(p.y - enemy_th.y), manhattan(p, unit.position)),
                )
                if guard_spawns:
                    if unit.position in SPAWN_POSITIONS:
                        return Action.pass_()
                    move_action = self._move_toward(
                        state, unit, guard_spawns[:1], prefer_right=False
                    )
                    if move_action is not None:
                        return move_action
            if unit.position in DEFENSE_POSITIONS_PU:
                return Action.pass_()
            move_action = self._move_toward(
                state, unit, DEFENSE_POSITIONS_PU, prefer_right=False
            )
            if move_action is not None:
                return move_action
            return Action.pass_()

        # 5. 進攻模式：移動到可以從直線 2~3 格 pull 到敵人的站位
        pull_spots = self._pu_pull_spots(state, enemies)
        if pull_spots:
            move_action = self._move_toward(state, unit, pull_spots, prefer_right=True)
            if move_action is not None:
                return move_action

        return self._move_to_goals(state, unit, prefer_right=True)

    def _pu_pull_spots(self, state: GameState, enemies: list[Unit]) -> list[Position]:
        spots: set[Position] = set()
        for enemy in enemies:
            for direction in DIRECTIONS:
                for dist in (2, 3):
                    pos = Position(
                        enemy.x - direction.delta_x * dist,
                        enemy.y - direction.delta_y * dist,
                    )
                    if not pos.is_valid() or state.unit_at(pos) is not None:
                        continue
                    if danger_level(state, pos) > 0:
                        continue
                    # 確認直線中間格是空的
                    blocked = False
                    for mid_d in range(1, dist):
                        mid = Position(
                            pos.x + direction.delta_x * mid_d,
                            pos.y + direction.delta_y * mid_d,
                        )
                        if not mid.is_valid() or state.unit_at(mid) is not None:
                            blocked = True
                            break
                    if not blocked:
                        spots.add(pos)
        return sorted(spots, key=lambda p: (abs(p.x - 6), abs(p.y - 3)))


if __name__ == "__main__":
    NormalBot().run()
