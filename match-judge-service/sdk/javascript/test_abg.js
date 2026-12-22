"use strict";

const assert = require("node:assert/strict");
const { Readable } = require("node:stream");
const { test } = require("node:test");

const abg = require("./abg.js");
const {
  Action,
  ActionKind,
  Bot,
  Direction,
  ExplosionMarker,
  GameState,
  GOAL_POSITIONS,
  Path,
  Position,
  Side,
  UnitCode,
  UnitName,
} = abg;

function makeRows(overrides = new Map()) {
  const rows = Array.from({ length: abg.BOARD_ROWS }, () =>
    Array.from({ length: abg.BOARD_COLS }, () => "#")
  );
  for (const [position, cellText] of overrides.entries()) {
    rows[position.y][position.x] = cellText;
  }
  return rows;
}

function createCollectingWriter() {
  return {
    chunks: [],
    write(chunk) {
      this.chunks.push(chunk);
    },
    text() {
      return this.chunks.join("");
    },
  };
}

test("Direction offsets, opposite, and apply", () => {
  assert.equal(Direction.deltaX(Direction.UP), 0);
  assert.equal(Direction.deltaY(Direction.UP), -1);
  assert.equal(Direction.deltaY(Direction.DOWN), 1);
  assert.equal(Direction.deltaX(Direction.LEFT), -1);
  assert.equal(Direction.deltaX(Direction.RIGHT), 1);
  assert.equal(Direction.opposite(Direction.UP), Direction.DOWN);
  assert.equal(Direction.opposite(Direction.LEFT), Direction.RIGHT);

  const origin = new Position(3, 3);
  assert.deepEqual(Direction.apply(Direction.UP, origin), new Position(3, 2));
  assert.deepEqual(origin.moved(Direction.RIGHT), new Position(4, 3));
});

test("Direction parse accepts constants and strings", () => {
  assert.equal(Direction.parse(Direction.UP), Direction.UP);
  assert.equal(Direction.parse(" Right "), Direction.RIGHT);
  assert.throws(() => Direction.parse("north"), /invalid direction/);
});

test("Position directionTo and validity", () => {
  const origin = new Position(3, 3);
  assert.equal(origin.directionTo(new Position(3, 4)), Direction.DOWN);
  assert.equal(origin.directionTo(new Position(5, 5)), null);

  assert.equal(new Position(0, 2).isValid(), true);
  assert.equal(new Position(0, 1).isValid(), false);
  assert.equal(new Position(12, 5).isValid(), false);
  assert.equal(new Position(6, 0).isValid(), true);
});

test("Action serializes commands", () => {
  assert.equal(Action.move(Direction.RIGHT).toCommand(UnitName.TH), "move right");
  assert.equal(Action.attack("up").toCommand(UnitName.LA), "attack up");
  assert.equal(Action.push(Direction.LEFT).toCommand(UnitName.TA), "push left");
  assert.equal(Action.pull(Direction.DOWN).toCommand(UnitName.PU), "pull down");
  assert.equal(
    Action.explosion(new Position(12, 3)).toCommand(UnitName.MA),
    "explosion 12 3"
  );
  for (const unitName of Object.values(UnitName)) {
    if (typeof unitName === "string") {
      assert.equal(Action.pass().toCommand(unitName), "pass");
    }
  }
  assert.equal(ActionKind.parse("move"), ActionKind.MOVE);
  assert.equal(ActionKind.parse("pass"), ActionKind.PASS);
});

test("Action rejects actions not allowed for unit", () => {
  assert.throws(
    () => Action.attack(Direction.UP).toCommand(UnitName.TH),
    /cannot perform action/
  );
  assert.throws(
    () => Action.explosion(new Position(1, 1)).toCommand(UnitName.LA),
    /cannot perform action/
  );
  assert.throws(
    () => Action.pull(Direction.UP).toCommand(UnitName.TA),
    /cannot perform action/
  );
});

test("Action rejects invalid explosion and pass arguments", () => {
  assert.throws(() => Action.explosion([12, 3]), TypeError);
  assert.throws(
    () => new Action(ActionKind.PASS, { direction: Direction.UP }),
    /does not take a direction/
  );
  assert.throws(
    () => new Action(ActionKind.PASS, { position: new Position(0, 2) }),
    /does not take a position/
  );
});

test("GameState parses units and explosion markers", () => {
  const rows = makeRows(
    new Map([
      [new Position(0, 2), "th_b_3"],
      [new Position(12, 3), "la_r_2|e_b_2|e_r_1"],
      [new Position(6, 6), "#|e_b_2"],
    ])
  );
  const state = new GameState(Side.BLUE, rows);

  assert.equal(state.myUnits().length, 1);
  assert.equal(state.enemyUnits().length, 1);

  const myTh = state.myUnit(UnitName.TH);
  assert.notEqual(myTh, null);
  assert.deepEqual(
    {
      name: myTh.name,
      side: myTh.side,
      hp: myTh.hp,
      position: myTh.position,
      isMine: myTh.isMine,
    },
    {
      name: UnitName.TH,
      side: Side.BLUE,
      hp: 3,
      position: new Position(0, 2),
      isMine: true,
    }
  );
  assert.equal(myTh.isEnemy, false);
  assert.deepEqual(state.explosionMarkersAt(new Position(12, 3)), [
    new ExplosionMarker(Side.BLUE, 2),
    new ExplosionMarker(Side.RED, 1),
  ]);
  assert.deepEqual(state.explosionMarkersAt(new Position(6, 6)), [
    new ExplosionMarker(Side.BLUE, 2),
  ]);
  assert.deepEqual(state.explosionMarkersAt(new Position(1, 1)), []);
});

test("GameState marks enemy units when red", () => {
  const rows = makeRows(
    new Map([
      [new Position(12, 2), "th_b_3"],
      [new Position(0, 2), "th_r_3"],
    ])
  );
  const state = new GameState("r", rows);
  assert.equal(state.unitAt(new Position(0, 2)).isMine, true);
  assert.equal(state.unitAt(new Position(12, 2)).isEnemy, true);
});

test("GameState rejects malformed board", () => {
  assert.throws(() => new GameState(Side.BLUE, makeRows().slice(0, 6)));
  assert.throws(() => new GameState("x", makeRows()));
});

test("GameState canMove respects bounds, corners, and occupancy", () => {
  const rows = makeRows(
    new Map([
      [new Position(1, 1), "tw0_b_3"],
      [new Position(1, 2), "th_b_3"],
    ])
  );
  const state = new GameState(Side.BLUE, rows);
  const unit = state.myUnit(UnitName.TW0);

  assert.equal(state.canMove(unit, Direction.LEFT), false);
  assert.equal(state.canMove(unit, Direction.DOWN), false);
  assert.equal(state.canMove(unit, Direction.UP), true);
});

test("GameState firstUnitInDirection scans for pull targets", () => {
  const rows = makeRows(
    new Map([
      [new Position(0, 3), "pu_b_3"],
      [new Position(3, 3), "la_r_3"],
      [new Position(4, 3), "th_r_3"],
    ])
  );
  const state = new GameState(Side.BLUE, rows);
  const caster = state.myUnit(UnitName.PU);

  const target = state.firstUnitInDirection(caster, Direction.RIGHT, 2, 3);
  assert.equal(target, state.enemyUnit(UnitName.LA));
  assert.equal(
    state.firstUnitInDirection(new Position(0, 0), Direction.RIGHT, 2, 3),
    null
  );
});

test("GameState attackTargets handles la cross", () => {
  const rows = makeRows(
    new Map([
      [new Position(6, 3), "la_b_3"],
      [new Position(7, 3), "th_r_3"],
      [new Position(8, 3), "tw0_r_3"],
      [new Position(7, 2), "pu_r_3"],
      [new Position(7, 4), "ta_r_3"],
    ])
  );
  const state = new GameState(Side.BLUE, rows);
  const la = state.myUnit(UnitName.LA);
  const targetNames = new Set(
    state.attackTargets(la, Direction.RIGHT).map((unit) => unit.name)
  );
  assert.deepEqual(
    targetNames,
    new Set([UnitName.TH, UnitName.TW0, UnitName.PU, UnitName.TA])
  );
});

test("GameState attackTargets default unit hits adjacent cell only", () => {
  const rows = makeRows(
    new Map([
      [new Position(6, 3), "tw0_b_3"],
      [new Position(7, 3), "th_r_3"],
      [new Position(8, 3), "ta_r_3"],
    ])
  );
  const state = new GameState(Side.BLUE, rows);
  const unit = state.myUnit(UnitName.TW0);
  assert.deepEqual(state.attackTargets(unit, Direction.RIGHT), [
    state.enemyUnit(UnitName.TH),
  ]);
});

test("GameState explosionCells and explosionTargets", () => {
  const rows = makeRows(
    new Map([
      [new Position(0, 3), "ma_b_3"],
      [new Position(11, 4), "ta_r_3"],
    ])
  );
  const state = new GameState(Side.BLUE, rows);
  const center = new Position(12, 4);
  const cells = state.explosionCells(center);
  assert.equal(
    cells.some((cell) => cell.equals(new Position(13, 4))),
    false
  );
  assert.equal(
    cells.some((cell) => cell.equals(new Position(12, 5))),
    false
  );
  assert.equal(
    cells.some((cell) => cell.equals(new Position(11, 3))),
    true
  );
  assert.deepEqual(state.explosionTargets(center), [
    state.enemyUnit(UnitName.TA),
  ]);
});

test("GameState findPath avoids units", () => {
  const rows = makeRows(
    new Map([
      [new Position(0, 3), "th_b_3"],
      [new Position(1, 3), "th_r_3"],
      [new Position(2, 3), "th_r_3"],
      [new Position(3, 3), "th_r_3"],
      [new Position(4, 3), "th_r_3"],
    ])
  );
  const state = new GameState(Side.BLUE, rows);
  const unit = state.myUnit(UnitName.TH);
  const path = state.findPath(unit, [new Position(6, 3)]);
  assert.ok(path instanceof Path);
  assert.deepEqual(path.destination, new Position(6, 3));
  assert.equal(path.length, 8);
  assert.deepEqual(path.nextStep, new Position(0, 2));
});

test("GameState findPath returns null when goal is occupied", () => {
  const rows = makeRows(
    new Map([
      [new Position(0, 3), "th_b_3"],
      [new Position(2, 3), "th_r_3"],
    ])
  );
  const state = new GameState(Side.BLUE, rows);
  const unit = state.myUnit(UnitName.TH);
  assert.equal(state.findPath(unit, [new Position(2, 3)]), null);
});

test("GameState shortestPathToGoal", () => {
  const state = new GameState(
    Side.BLUE,
    makeRows(new Map([[new Position(0, 3), "th_b_3"]]))
  );
  const unit = state.myUnit(UnitName.TH);
  const path = state.shortestPathToGoal(unit);
  assert.ok(path instanceof Path);
  assert.equal(path.length, 12);
  assert.equal(
    GOAL_POSITIONS.some((goal) => goal.equals(path.destination)),
    true
  );
  assert.equal(path.nextDirection, Direction.RIGHT);
});

test("Path has no next direction at goal", () => {
  const path = new Path(new Position(12, 2), []);
  assert.equal(path.nextStep, null);
  assert.equal(path.nextDirection, null);
  assert.equal(path.destination, null);
});

class TestBot extends Bot {
  chooseUnits() {
    return [UnitCode.TH, UnitCode.TW, UnitCode.LA];
  }

  onAction(state, unit) {
    console.log("debug from callback");
    if (
      state.mySide !== Side.BLUE ||
      unit.name !== UnitName.TH ||
      !unit.isMine
    ) {
      throw new Error("unexpected state or unit");
    }
    return Action.move(Direction.RIGHT);
  }
}

test("Bot run handshake and action loop", async () => {
  const boardLines = makeRows(
    new Map([[new Position(0, 2), "th_b_3"]])
  ).map((row) => row.join(" "));
  const inputText = `init b\nth\n${boardLines.join("\n")}\n`;
  const output = createCollectingWriter();
  const errorOutput = createCollectingWriter();
  const bot = new TestBot();

  await bot.run({
    input: Readable.from([inputText]),
    output,
    errorOutput,
  });

  assert.equal(output.text(), "th tw la\nmove right\n");
  assert.equal(errorOutput.text(), "debug from callback\n");
});
