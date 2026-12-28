"""Hard 強化 Bot（tw + la + ma）

策略（主軸：殲滅敵人、控場干擾，而非盲目衝家）：
- 威脅計算：精確評估敵方攻擊、la 十字、pu 拉線、ta 推位、ma 爆炸預警、th 雙步突破距離
- 移動預判：記錄上一回合敵人位置推算移動趨勢，提供 ma 爆裂魔法預瞄與截擊
- 擋路封門：敵方（尤其 th）接近突破距離時優先封鎖出生點與瓶頸格，平常也會卡住敵人退路
- 圍攻集火：選出共同焦點目標，讓 tw0 / tw1 包夾卡退路、la 尋找多目標十字攻擊
- 干擾牽制：優先打斷／點殺敵方 ma 與高威脅單位，並避免我方 ma 在危險中被移動或擊殺
"""

from __future__ import annotations

from collections import deque
from typing import Iterable

from abg import (
    Action,
    BOARD_COLS,
    BOARD_ROWS,
    Bot,
    Direction,
    GOAL_POSITIONS,
    GameState,
    Position,
    SPAWN_POSITIONS,
    Unit,
    UnitCode,
    UnitName,
    is_valid_position,
)

ALL_DIRS = (
    Direction.UP,
    Direction.DOWN,
    Direction.LEFT,
    Direction.RIGHT,
)
OFFENSE_DIRS = (
    Direction.RIGHT,
    Direction.UP,
    Direction.DOWN,
    Direction.LEFT,
)
DEFENSE_DIRS = (
    Direction.LEFT,
    Direction.UP,
    Direction.DOWN,
    Direction.RIGHT,
)

UNIT_KILL_VALUE = {
    UnitName.MA: 5.0,
    UnitName.LA: 4.5,
    UnitName.PU: 4.0,
    UnitName.TH: 3.8,
    UnitName.TA: 3.0,
    UnitName.TW0: 2.6,
    UnitName.TW1: 2.6,
}

ALL_VALID_POSITIONS = tuple(
    Position(x, y)
    for y in range(BOARD_ROWS)
    for x in range(BOARD_COLS)
    if is_valid_position(Position(x, y))
)


def manhattan(a: Position, b: Position) -> int:
    return abs(a.x - b.x) + abs(a.y - b.y)


def clamp(value: int, low: int, high: int) -> int:
    return max(low, min(high, value))


def explosion_turns_at(state: GameState, pos: Position) -> int | None:
    markers = state.explosion_markers_at(pos)
    if not markers:
        return None
    return min(marker.remaining_turns for marker in markers)


def has_enemy_explosion_marker(state: GameState) -> bool:
    for pos in ALL_VALID_POSITIONS:
        for marker in state.explosion_markers_at(pos):
            if marker.side is not state.my_side:
                return True
    return False


def la_cross_cells(origin: Position, direction: Direction) -> list[Position]:
    dx, dy = direction.delta_x, direction.delta_y
    center = Position(origin.x + dx, origin.y + dy)
    raw = (
        center,
        Position(origin.x + 2 * dx, origin.y + 2 * dy),
        Position(center.x + dy, center.y - dx),
        Position(center.x - dy, center.y + dx),
    )
    return [pos for pos in raw if pos.is_valid()]


def bfs_distance_map(
    state: GameState,
    starts: Iterable[Position],
    blocked: set[Position] | None = None,
) -> dict[Position, int]:
    """回傳從 starts 出發到各合法空格的最短路徑距離（不含起點佔位阻擋）。"""
    blocked_set = blocked or set()
    dist: dict[Position, int] = {}
    queue: deque[Position] = deque()

    for start in starts:
        if start.is_valid() and start not in dist:
            dist[start] = 0
            queue.append(start)

    while queue:
        cur = queue.popleft()
        next_d = dist[cur] + 1
        for direction in ALL_DIRS:
            nxt = cur.moved(direction)
            if not nxt.is_valid() or nxt in dist:
                continue
            if nxt in blocked_set:
                continue
            if state.unit_at(nxt) is not None:
                continue
            dist[nxt] = next_d
            queue.append(nxt)
    return dist


def compute_threat_map(state: GameState) -> dict[Position, float]:
    """估算敵方對每個格子在下一回合造成的綜合威脅值。"""
    threat: dict[Position, float] = {pos: 0.0 for pos in ALL_VALID_POSITIONS}

    for enemy in state.enemy_units():
        if enemy.name is UnitName.TH:
            continue
        if enemy.name is UnitName.LA:
            for direction in ALL_DIRS:
                for cell in la_cross_cells(enemy.position, direction):
                    threat[cell] += 1.25
        else:
            for direction in ALL_DIRS:
                adj = enemy.position.moved(direction)
                if adj.is_valid():
                    threat[adj] += 1.0

        # pu 直線拉人干擾威脅
        if enemy.name is UnitName.PU:
            for direction in ALL_DIRS:
                front = enemy.position.moved(direction)
                if not front.is_valid() or state.unit_at(front) is not None:
                    continue
                for dist in (2, 3):
                    line_pos = Position(
                        enemy.x + direction.delta_x * dist,
                        enemy.y + direction.delta_y * dist,
                    )
                    if not line_pos.is_valid():
                        break
                    threat[line_pos] += 0.65
                    if state.unit_at(line_pos) is not None:
                        break

        # ta 相鄰推人位移威脅
        if enemy.name is UnitName.TA:
            for direction in ALL_DIRS:
                adj = enemy.position.moved(direction)
                if adj.is_valid():
                    threat[adj] += 0.6

    # 場上所有倒數爆炸標記（不分敵我）
    for pos in ALL_VALID_POSITIONS:
        turns = explosion_turns_at(state, pos)
        if turns is not None:
            threat[pos] += 5.0 if turns <= 1 else 1.8

    return threat


def enemy_disruption_risk(state: GameState, ma_unit: Unit) -> bool:
    """檢查我方 ma 下一回合是否極可能被敵方擊殺、推走或拉走而中斷詠唱。"""
    turns = explosion_turns_at(state, ma_unit.position)
    if turns is not None and turns <= 1:
        return True

    for enemy in state.enemy_units():
        dist = manhattan(enemy.position, ma_unit.position)
        # 敵人貼身且能攻擊／推人（hp <= 2 或對方有 ta）
        if dist == 1 and enemy.name is not UnitName.TH:
            if ma_unit.hp <= 2 or enemy.name is UnitName.TA:
                return True
        # 敵方 pu 直線 2~3 格瞄準到 ma 且中間無阻擋
        if enemy.name is UnitName.PU:
            for direction in ALL_DIRS:
                front = enemy.position.moved(direction)
                if not front.is_valid() or state.unit_at(front) is not None:
                    continue
                target = state.first_unit_in_direction(enemy, direction, 2, 3)
                if target is not None and target.is_mine and target.name is UnitName.MA:
                    return True
        # 敵方 la 在 2 格內且 ma 血量不滿（容易被十字持續壓死）
        if enemy.name is UnitName.LA and ma_unit.hp <= 2 and dist <= 2:
            for direction in ALL_DIRS:
                if ma_unit.position in la_cross_cells(enemy.position, direction):
                    return True

    return False


class HardBot(Bot):
    def __init__(self) -> None:
        self._last_enemy_pos: dict[UnitName, Position] = {}
        self._enemy_vel: dict[UnitName, tuple[int, int]] = {}
        self._last_enemy_spell_seen = False

    def choose_units(self) -> list[UnitCode]:
        # la 在 (0,2)、tw1 在 (0,3) + tw0 在 (1,3)、ma 在 (0,4) 受到雙重掩護
        return [UnitCode.LA, UnitCode.TW, UnitCode.MA]

    def _update_tracking(self, state: GameState) -> None:
        current: dict[UnitName, Position] = {}
        for enemy in state.enemy_units():
            current[enemy.name] = enemy.position
            prev = self._last_enemy_pos.get(enemy.name)
            if prev is not None:
                self._enemy_vel[enemy.name] = (
                    clamp(enemy.x - prev.x, -1, 1),
                    clamp(enemy.y - prev.y, -1, 1),
                )
            else:
                self._enemy_vel.setdefault(enemy.name, (0, 0))
        # 移除已陣亡敵人的舊紀錄
        for name in list(self._enemy_vel.keys()):
            if name not in current:
                del self._enemy_vel[name]
        self._last_enemy_pos = current
        self._last_enemy_spell_seen = has_enemy_explosion_marker(state)

    def _predict_enemy_pos(
        self,
        state: GameState,
        enemy: Unit,
        turns_ahead: int,
    ) -> Position:
        """依移動趨勢預判敵方未來位置；詠唱中的敵方 ma 或正在貼身交戰的單位視為留在原地。"""
        # 敵方 ma 且場上有敵方爆炸預警 -> 高機率正在詠唱原地不動
        if enemy.name is UnitName.MA and self._last_enemy_spell_seen:
            return enemy.position

        # 若敵方非 th 單位正與我方貼身交戰，高機率原地對砍
        if enemy.name is not UnitName.TH and any(
            manhattan(enemy.position, ally.position) <= 1 for ally in state.my_units()
        ):
            return enemy.position

        vx, vy = self._enemy_vel.get(enemy.name, (0, 0))
        if vx == 0 and vy == 0:
            # 沒有明確速度紀錄時，對進攻型 th 預判往我方（左）推進
            if enemy.name is UnitName.TH:
                vx = -1
            elif enemy.x >= 10:
                vx = 0
            else:
                vx = -1 if enemy.x > 4 else 0

        pos = enemy.position
        steps = 2 if enemy.name is UnitName.TH else 1
        for _ in range(turns_ahead * steps):
            cand_x = Position(pos.x + vx, pos.y)
            cand_y = Position(pos.x, pos.y + vy)
            if vx != 0 and cand_x.is_valid():
                pos = cand_x
            elif vy != 0 and cand_y.is_valid():
                pos = cand_y
        return pos

    def on_action(self, state: GameState, unit: Unit) -> Action:
        self._update_tracking(state)
        enemies = state.enemy_units()

        # 1. 敵人全滅才推進終點收官
        if not enemies:
            return self._finish_game(state, unit)

        # 2. 若這一步能直接走進終點獲勝，立刻拿下
        for direction in OFFENSE_DIRS:
            if state.can_move(unit, direction) and unit.position.moved(direction) in GOAL_POSITIONS:
                return Action.move(direction)

        threat = compute_threat_map(state)
        urgent_blocker_plan = self._compute_spawn_block_plan(state, enemies)
        focus_target = self._select_focus_target(state, enemies)

        if unit.name is UnitName.MA:
            return self._decide_ma(state, unit, enemies, threat)
        if unit.name is UnitName.LA:
            return self._decide_la(state, unit, enemies, threat, focus_target, urgent_blocker_plan)
        if unit.name in (UnitName.TW0, UnitName.TW1):
            return self._decide_tw(state, unit, enemies, threat, focus_target, urgent_blocker_plan)

        return Action.pass_()

    def _finish_game(self, state: GameState, unit: Unit) -> Action:
        path = state.shortest_path_to_goal(unit)
        if path is not None and path.next_direction is not None:
            return Action.move(path.next_direction)
        for direction in OFFENSE_DIRS:
            if state.can_move(unit, direction):
                return Action.move(direction)
        return Action.pass_()

    # ------------------------------------------------------------------
    # 擋路與圍攻焦點規劃
    # ------------------------------------------------------------------
    def _compute_spawn_block_plan(
        self, state: GameState, enemies: list[Unit]
    ) -> dict[UnitName, Position]:
        """當敵人接近我方出生點突破距離時，指派最適合的單位封門卡位。"""
        threats: list[tuple[int, Unit]] = []
        spawn_dist = bfs_distance_map(state, SPAWN_POSITIONS)

        # 檢查每個敵人對出生點的威脅距離（th 每回合動 2 步，提早拉高封門警戒）
        for enemy in enemies:
            best_d = 999
            if enemy.position in SPAWN_POSITIONS:
                best_d = 0
            else:
                for direction in ALL_DIRS:
                    adj = enemy.position.moved(direction)
                    if adj in spawn_dist:
                        best_d = min(best_d, spawn_dist[adj] + 1)
            limit = 10 if enemy.name is UnitName.TH else 5
            if best_d <= limit:
                effective_turns = (best_d + 1) // 2 if enemy.name is UnitName.TH else best_d
                threats.append((effective_turns, enemy))

        if not threats:
            return {}

        threats.sort(key=lambda item: (item[0], item[1].x))
        primary_turns, primary_enemy = threats[0]

        # 需要封鎖的出生點順序：先封對準敵人 y 座標的格子
        spawns_sorted = sorted(
            SPAWN_POSITIONS,
            key=lambda p: (abs(p.y - primary_enemy.y), manhattan(p, primary_enemy.position)),
        )

        # 不讓 ma 主動當守門肉盾（除非別無選擇）
        allies = [a for a in state.my_units() if a.name is not UnitName.MA]
        if not allies:
            allies = state.my_units()

        plan: dict[UnitName, Position] = {}
        used_allies: set[UnitName] = set()
        # 敵方 th 存活或威脅逼近時直接封死 3 個出生點（缺人就盡量封）
        need_count = 3 if (primary_enemy.name is UnitName.TH or primary_turns <= 3) else 2

        for spawn in spawns_sorted[:need_count]:
            occupant = state.unit_at(spawn)
            if occupant is not None and occupant.is_mine and occupant.name is not UnitName.MA:
                plan[occupant.name] = spawn
                used_allies.add(occupant.name)
                continue

            # 找距離該出生點最近的可用單位補位
            candidates = [a for a in allies if a.name not in used_allies]
            if not candidates:
                break
            chosen = min(candidates, key=lambda a: (manhattan(a.position, spawn), a.x))
            plan[chosen.name] = spawn
            used_allies.add(chosen.name)

        return plan

    def _select_focus_target(self, state: GameState, enemies: list[Unit]) -> Unit:
        """選出全隊共同圍攻／干擾的焦點目標。"""
        my_units = state.my_units()

        def target_score(enemy: Unit) -> float:
            score = UNIT_KILL_VALUE.get(enemy.name, 2.5)
            # 殘血優先集火收割
            score += (3 - enemy.hp) * 2.2
            # 貼近我方門線者極高優先
            if enemy.x <= 5:
                score += (6 - enemy.x) * 1.4
            # 離我方主力越近越容易圍攻擊殺
            avg_dist = sum(manhattan(a.position, enemy.position) for a in my_units) / max(1, len(my_units))
            score -= avg_dist * 0.35
            # 正在詠唱的敵方 ma 是絕佳干擾／擊殺目標
            if enemy.name is UnitName.MA and self._last_enemy_spell_seen:
                score += 3.0
            # 站在即將引爆格裡的敵人容易被補刀收掉
            turns = explosion_turns_at(state, enemy.position)
            if turns is not None:
                score += 1.5 if turns <= 1 else 0.7
            return score

        return max(enemies, key=target_score)

    # ------------------------------------------------------------------
    # MA：高價值預判轟炸 + 防中斷走位
    # ------------------------------------------------------------------
    def _decide_ma(
        self,
        state: GameState,
        unit: Unit,
        enemies: list[Unit],
        threat: dict[Position, float],
    ) -> Action:
        # 1. 若面臨緊急引爆或即將被中斷／擊殺，先保命走位
        if enemy_disruption_risk(state, unit):
            escape_dir = self._best_move_dir(
                state, unit, [], threat, prefer_safe=True, defend_mode=True
            )
            if escape_dir is not None:
                return Action.move(escape_dir)
            # 逃不掉時至少能砍貼身殘血敵人一刀
            atk = self._best_tw_attack(state, unit)
            if atk is not None:
                return Action.attack(atk)

        # 2. 若身旁有 hp == 1 的高威脅敵人可直接收頭
        for direction in ALL_DIRS:
            targets = state.attack_targets(unit, direction)
            if targets and targets[0].is_enemy and targets[0].hp <= 1:
                if UNIT_KILL_VALUE.get(targets[0].name, 2.0) >= 3.5 or targets[0].x <= 5:
                    return Action.attack(direction)

        # 3. 評估最佳 3x3 explosion 落點（結合目前與預判位置）
        best_center = self._find_best_explosion_center(state, unit, enemies)
        if best_center is not None:
            return Action.explosion(best_center)

        # 4. 沒有理想轟炸點時往安全後排調整站位
        safe_move = self._best_move_dir(
            state,
            unit,
            [Position(1, 5), Position(2, 5), Position(1, 1), Position(2, 1), Position(0, 4)],
            threat,
            prefer_safe=True,
            defend_mode=True,
        )
        if safe_move is not None:
            return Action.move(safe_move)
        return Action.pass_()

    def _find_best_explosion_center(
        self, state: GameState, ma_unit: Unit, enemies: list[Unit]
    ) -> Position | None:
        predicted_info: list[tuple[Unit, Position, float]] = []
        for enemy in enemies:
            pred = self._predict_enemy_pos(state, enemy, turns_ahead=2)
            base_val = UNIT_KILL_VALUE.get(enemy.name, 2.5)
            # 殘血與逼近家門加權
            if enemy.hp == 1:
                base_val += 3.5
            elif enemy.hp == 2:
                base_val += 1.2
            if enemy.x <= 5:
                base_val += (6 - enemy.x) * 0.6
            predicted_info.append((enemy, pred, base_val))

        best_center: Position | None = None
        best_score = 0.5  # 至少要有合理期望收益

        for center in ALL_VALID_POSITIONS:
            cells = set(state.explosion_cells(center))

            # 嚴禁無故炸自己
            if ma_unit.position in cells:
                continue

            score = 0.0
            hit_enemies = 0
            for enemy, pred_pos, value in predicted_info:
                hit_pred = pred_pos in cells
                hit_now = enemy.position in cells
                if hit_pred:
                    score += value * 1.15
                    hit_enemies += 1
                elif hit_now:
                    # 仍在當格（可能不動或被我方擋住）
                    weight = 0.95 if enemy.name is UnitName.MA and self._last_enemy_spell_seen else 0.55
                    score += value * weight
                    hit_enemies += 1
                elif manhattan(pred_pos, center) <= 2:
                    # 貼邊封走位小幅加分
                    score += 0.2

            # 多人同時吃傷害加成
            if hit_enemies >= 2:
                score += (hit_enemies - 1) * 1.8

            # 扣分：避開誤傷隊友與自家出生點
            for ally in state.my_units():
                if ally.name is UnitName.MA:
                    continue
                if ally.position in cells:
                    score -= 2.4 if ally.hp > 1 else 6.0

            own_spawn_overlap = sum(1 for sp in SPAWN_POSITIONS if sp in cells)
            if own_spawn_overlap > 0:
                enemy_on_spawn = any(e.position in SPAWN_POSITIONS and e.position in cells for e in enemies)
                if not enemy_on_spawn:
                    score -= own_spawn_overlap * 2.0

            # 稍微偏好覆蓋 9 格完整區域，避免浪費在邊角
            score += len(cells) * 0.03

            if score > best_score:
                best_score = score
                best_center = center

        return best_center

    # ------------------------------------------------------------------
    # LA：多目標十字收割 + 受控換血 + 封門
    # ------------------------------------------------------------------
    def _decide_la(
        self,
        state: GameState,
        unit: Unit,
        enemies: list[Unit],
        threat: dict[Position, float],
        focus_target: Unit,
        block_plan: dict[UnitName, Position],
    ) -> Action:
        cur_turns = explosion_turns_at(state, unit.position)
        must_block = unit.name in block_plan

        # 1. 評估十字攻擊（允許在「擊殺重要敵人且不死隊友」時做划算換血）
        best_atk_dir, best_atk_score = self._best_la_attack(state, unit)
        if best_atk_dir is not None:
            # 除非正站在緊急爆炸上且沒有擊殺高危目標，否則先砍人
            if cur_turns is None or cur_turns > 1 or best_atk_score >= 6.0:
                return Action.attack(best_atk_dir)

        # 2. 若在 1 回合緊急爆炸上，且沒有必須死守的敵方貼門威脅，才優先躲避
        enemy_th = state.enemy_unit(UnitName.TH)
        door_crisis = enemy_th is not None and enemy_th.x <= 4 and unit.position in SPAWN_POSITIONS
        if cur_turns is not None and cur_turns <= 1 and not door_crisis:
            escape_dir = self._best_move_dir(
                state, unit, [], threat, prefer_safe=True, defend_mode=True
            )
            if escape_dir is not None:
                return Action.move(escape_dir)

        # 3. 若被指派封門擋路，立刻補位並守住（但非 th 敵人已在跟隊友單挑且距門非貼身時，優先幫打圍殺）
        non_th_duel = (
            enemy_th is None
            and focus_target.x >= 2
            and any(
                ally.name is not UnitName.LA and manhattan(ally.position, focus_target.position) == 1
                for ally in state.my_units()
            )
        )
        if must_block and not non_th_duel:
            goal = block_plan[unit.name]
            if unit.position == goal:
                # 若沒有緊急危險或貼門危機就原地卡死門線，同時找機會攻擊
                return Action.pass_()
            move_dir = self._best_move_dir(
                state, unit, [goal], threat, prefer_safe=False, defend_mode=True
            )
            if move_dir is not None:
                return Action.move(move_dir)

        # 4. 尋找能對焦點目標／多目標十字輸出的最佳站位（圍攻並躲爆炸）
        anchor_spots = self._la_surround_spots(state, focus_target, enemies, threat)
        if unit.position in anchor_spots and (cur_turns is None):
            return Action.pass_()
        move_dir = self._best_move_dir(
            state,
            unit,
            anchor_spots,
            threat,
            prefer_safe=(cur_turns is not None),
            defend_mode=False,
        )
        if move_dir is not None:
            return Action.move(move_dir)

        # 5. 兜底追擊焦點目標
        chase_dir = self._best_move_dir(
            state, unit, [focus_target.position], threat, prefer_safe=True, defend_mode=False
        )
        if chase_dir is not None:
            return Action.move(chase_dir)
        return Action.pass_()

    def _best_la_attack(self, state: GameState, unit: Unit) -> tuple[Direction | None, float]:
        best_dir: Direction | None = None
        best_score = 0.0

        for direction in ALL_DIRS:
            targets = state.attack_targets(unit, direction)
            enemies = [t for t in targets if t.is_enemy]
            if not enemies:
                continue
            allies = [t for t in targets if t.is_mine]

            score = 0.0
            for enemy in enemies:
                score += 2.2
                if enemy.hp <= 1:
                    score += UNIT_KILL_VALUE.get(enemy.name, 2.5) + 1.5
                if enemy.x <= 4:
                    score += 1.5
                if enemy.name is UnitName.MA and self._last_enemy_spell_seen:
                    score += 1.5

            # 嚴格懲罰誤傷隊友（除非淨賺極高且不會殺死隊友）
            for ally in allies:
                if ally.hp <= 1:
                    score -= 10.0
                elif ally.name is UnitName.MA:
                    score -= 6.5
                else:
                    score -= 3.8

            if score > best_score:
                best_score = score
                best_dir = direction

        return best_dir, best_score

    def _la_surround_spots(
        self,
        state: GameState,
        focus_target: Unit,
        enemies: list[Unit],
        threat: dict[Position, float],
    ) -> list[Position]:
        """計算 la 可安全命中焦點（或同時命中多敵）的候選站位。"""
        scored: list[tuple[float, Position]] = []
        for pos in ALL_VALID_POSITIONS:
            occupant = state.unit_at(pos)
            if occupant is not None and occupant.name is not UnitName.LA:
                continue
            if explosion_turns_at(state, pos) is not None and explosion_turns_at(state, pos) <= 1:
                continue
            # 確認該格往某一方向十字能打到敵人
            best_hit = 0.0
            for direction in ALL_DIRS:
                cells = set(la_cross_cells(pos, direction))
                if any(a.position in cells for a in state.my_units() if a.position != pos):
                    continue
                hits = [e for e in enemies if e.position in cells]
                if not hits:
                    continue
                val = len(hits) * 2.0
                if focus_target in hits:
                    val += 2.5
                best_hit = max(best_hit, val)
            if best_hit <= 0.0:
                continue
            # 偏好安全（較少敵人可回擊）且偏左側守衛的射擊點
            score = best_hit - threat[pos] * 0.7 - abs(pos.y - focus_target.y) * 0.1
            scored.append((score, pos))

        scored.sort(key=lambda item: item[0], reverse=True)
        return [pos for _, pos in scored[:6]]

    # ------------------------------------------------------------------
    # TW0 / TW1：包夾圍攻、擋退路、護 ma 與封門
    # ------------------------------------------------------------------
    def _decide_tw(
        self,
        state: GameState,
        unit: Unit,
        enemies: list[Unit],
        threat: dict[Position, float],
        focus_target: Unit,
        block_plan: dict[UnitName, Position],
    ) -> Action:
        cur_turns = explosion_turns_at(state, unit.position)

        # 1. 有能擊殺或打到焦點／高威脅敵人的機會就攻擊
        atk_dir = self._best_tw_attack(state, unit)
        if atk_dir is not None:
            target = state.attack_targets(unit, atk_dir)[0]
            # 若即將被炸死且無法收頭高危敵人，先躲爆炸
            if cur_turns is not None and cur_turns <= 1 and target.hp > 1:
                escape_dir = self._best_move_dir(
                    state, unit, [], threat, prefer_safe=True, defend_mode=True
                )
                if escape_dir is not None:
                    return Action.move(escape_dir)
            return Action.attack(atk_dir)

        # 2. 緊急躲避 1 回合內引爆的格子（貼門危機下寧願硬吃也不放空門）
        enemy_th = state.enemy_unit(UnitName.TH)
        door_crisis = enemy_th is not None and enemy_th.x <= 4 and unit.position in SPAWN_POSITIONS
        if cur_turns is not None and cur_turns <= 1 and not door_crisis:
            escape_dir = self._best_move_dir(
                state, unit, [], threat, prefer_safe=True, defend_mode=True
            )
            if escape_dir is not None:
                return Action.move(escape_dir)

        # 3. 若敵方（尤其 th）已被清掉，或威脅仍在左半場外，才主動出去圍殺
        if unit.name in block_plan:
            goal = block_plan[unit.name]
            if unit.position == goal:
                return Action.pass_()
            move_dir = self._best_move_dir(
                state, unit, [goal], threat, prefer_safe=False, defend_mode=True
            )
            if move_dir is not None:
                return Action.move(move_dir)

        # 4. 保護我方 ma（若有敵人逼近 ma，優先攔截該敵人）
        my_ma = state.my_unit(UnitName.MA)
        if my_ma is not None and unit.name is UnitName.TW0 and not (
            enemy_th is not None and enemy_th.x <= 8
        ):
            ma_threat_enemies = [
                e for e in enemies if manhattan(e.position, my_ma.position) <= 3
            ]
            if ma_threat_enemies:
                target_e = min(ma_threat_enemies, key=lambda e: manhattan(e.position, my_ma.position))
                guard_spots = self._surround_target_spots(state, unit, target_e, threat)
                if guard_spots:
                    move_dir = self._best_move_dir(
                        state, unit, guard_spots, threat, prefer_safe=True, defend_mode=True
                    )
                    if move_dir is not None:
                        return Action.move(move_dir)

        # 5. 包夾圍攻焦點目標並卡住其退路（prefer 右側截擊，讓敵人跑不回自家）
        surround_spots = self._surround_target_spots(state, unit, focus_target, threat)
        if surround_spots:
            move_dir = self._best_move_dir(
                state, unit, surround_spots, threat, prefer_safe=True, defend_mode=False
            )
            if move_dir is not None:
                return Action.move(move_dir)

        return self._best_move_dir_or_pass(state, unit, [focus_target.position], threat)

    def _best_tw_attack(self, state: GameState, unit: Unit) -> Direction | None:
        best_dir: Direction | None = None
        best_score = 0.0

        for direction in ALL_DIRS:
            targets = state.attack_targets(unit, direction)
            if not targets or not targets[0].is_enemy:
                continue
            enemy = targets[0]
            score = UNIT_KILL_VALUE.get(enemy.name, 2.5)
            if enemy.hp <= 1:
                score += 6.0
            elif enemy.hp == 2:
                score += 1.5
            if enemy.x <= 5:
                score += 2.0
            if enemy.name is UnitName.MA and self._last_enemy_spell_seen:
                score += 2.5
            if score > best_score:
                best_score = score
                best_dir = direction

        return best_dir

    def _surround_target_spots(
        self,
        state: GameState,
        unit: Unit,
        target: Unit,
        threat: dict[Position, float],
    ) -> list[Position]:
        """計算圍攻並封堵敵人退路的相鄰站位。"""
        scored: list[tuple[float, Position]] = []
        # 若另一隻 tw 已站在目標一側，這隻偏好站到對面形成包夾
        other_tw_pos = None
        other_name = UnitName.TW1 if unit.name is UnitName.TW0 else UnitName.TW0
        other_tw = state.my_unit(other_name)
        if other_tw is not None:
            other_tw_pos = other_tw.position

        for direction in ALL_DIRS:
            pos = target.position.moved(direction)
            if not pos.is_valid():
                continue
            occupant = state.unit_at(pos)
            if occupant is not None and occupant.position != unit.position:
                continue
            score = 0.0
            # 卡在敵人右側（退路）或左側（進路）加分
            if target.x <= 5 and pos.x < target.x:
                score += 1.8  # 敵人快進我家，優先卡在他左邊擋路
            elif target.x > 5 and pos.x > target.x:
                score += 1.2  # 在中後場圍殺，優先卡在敵人退路右側
            if other_tw_pos is not None and manhattan(other_tw_pos, target.position) <= 2:
                # 距離另一隻 tw 越遠越像包夾（避免擠在同一邊吃 AoE）
                score += manhattan(pos, other_tw_pos) * 0.45
            score -= threat[pos] * 0.65
            score -= manhattan(unit.position, pos) * 0.25
            scored.append((score, pos))

        scored.sort(key=lambda item: item[0], reverse=True)
        return [pos for _, pos in scored]

    # ------------------------------------------------------------------
    # 帶威脅代價的 Dijkstra / 移動決策
    # ------------------------------------------------------------------
    def _best_move_dir(
        self,
        state: GameState,
        unit: Unit,
        goals: list[Position],
        threat: dict[Position, float],
        prefer_safe: bool,
        defend_mode: bool,
    ) -> Direction | None:
        order = DEFENSE_DIRS if defend_mode else OFFENSE_DIRS
        cur_turns = explosion_turns_at(state, unit.position)

        # 若無指定目標或純逃生，直接選鄰近威脅最低的格子
        if not goals:
            best_dir: Direction | None = None
            best_val = 999.0
            for idx, direction in enumerate(order):
                if not state.can_move(unit, direction):
                    continue
                nxt = unit.position.moved(direction)
                # 避免往無法離開的角落縮
                exits = sum(1 for d in ALL_DIRS if nxt.moved(d).is_valid() and state.unit_at(nxt.moved(d)) is None)
                val = threat[nxt] - exits * 0.08 + idx * 0.01
                if defend_mode:
                    val += nxt.x * 0.02
                if val < best_val:
                    best_val = val
                    best_dir = direction
            return best_dir

        # 若目標本身被佔住，改算距離這些目標最近的可走鄰格
        valid_goals: set[Position] = set()
        for goal in goals:
            if not goal.is_valid():
                continue
            occ = state.unit_at(goal)
            if occ is None or occ.position == unit.position:
                valid_goals.add(goal)
            else:
                for direction in ALL_DIRS:
                    adj = goal.moved(direction)
                    if adj.is_valid() and state.unit_at(adj) is None:
                        valid_goals.add(adj)

        if not valid_goals:
            return None
        if unit.position in valid_goals:
            return None

        # 輕量加權尋路（考慮爆炸預警與威脅值）
        import heapq

        dist: dict[Position, float] = {unit.position: 0.0}
        first_step: dict[Position, Direction] = {}
        pq: list[tuple[float, int, Position]] = [(0.0, 0, unit.position)]
        counter = 0

        while pq:
            cost, _, cur = heapq.heappop(pq)
            if cost > dist.get(cur, 1e9):
                continue
            if cur in valid_goals:
                chosen = first_step.get(cur)
                if chosen is not None and prefer_safe:
                    nxt = unit.position.moved(chosen)
                    nxt_turns = explosion_turns_at(state, nxt)
                    if nxt_turns is not None and nxt_turns <= 1 and (cur_turns is None or cur_turns > 1):
                        # 寧可不走進 1 回合內爆炸格
                        continue
                return chosen

            for direction in order:
                nxt = cur.moved(direction)
                if not nxt.is_valid():
                    continue
                if state.unit_at(nxt) is not None and nxt != unit.position:
                    continue
                step_cost = 1.0
                if prefer_safe:
                    step_cost += threat[nxt] * 0.45
                else:
                    turns = explosion_turns_at(state, nxt)
                    if turns is not None and turns <= 1:
                        step_cost += 2.5
                new_cost = cost + step_cost
                if new_cost < dist.get(nxt, 1e9):
                    dist[nxt] = new_cost
                    first_step[nxt] = direction if cur == unit.position else first_step[cur]
                    counter += 1
                    heapq.heappush(pq, (new_cost, counter, nxt))

        return None

    def _best_move_dir_or_pass(
        self,
        state: GameState,
        unit: Unit,
        goals: list[Position],
        threat: dict[Position, float],
    ) -> Action:
        move_dir = self._best_move_dir(
            state, unit, goals, threat, prefer_safe=True, defend_mode=False
        )
        if move_dir is not None:
            return Action.move(move_dir)
        return Action.pass_()


if __name__ == "__main__":
    HardBot().run()
