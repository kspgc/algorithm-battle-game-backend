"use strict";

const readline = require("node:readline");

const BOARD_COLS = 13;
const BOARD_ROWS = 7;

const Side = Object.freeze({
  BLUE: "b",
  RED: "r",
  parse(value) {
    if (value === Side.BLUE || value === Side.RED) {
      return value;
    }
    if (typeof value === "string") {
      const normalized = value.trim().toLowerCase();
      if (normalized === "b") {
        return Side.BLUE;
      }
      if (normalized === "r") {
        return Side.RED;
      }
    }
    throw new Error(`invalid side: ${String(value)}`);
  },
});

const UnitCode = Object.freeze({
  TH: "th",
  TW: "tw",
  LA: "la",
  PU: "pu",
  TA: "ta",
  MA: "ma",
  parse(value) {
    if (typeof value !== "string") {
      throw new Error(`invalid unit code: ${String(value)}`);
    }
    const normalized = value.trim().toLowerCase();
    for (const unitCode of Object.values(UnitCode)) {
      if (typeof unitCode === "string" && unitCode === normalized) {
        return unitCode;
      }
    }
    throw new Error(`invalid unit code: ${String(value)}`);
  },
});

const UnitName = Object.freeze({
  TH: "th",
  TW0: "tw0",
  TW1: "tw1",
  LA: "la",
  PU: "pu",
  TA: "ta",
  MA: "ma",
  parse(value) {
    if (typeof value !== "string") {
      throw new Error(`invalid unit name: ${String(value)}`);
    }
    const normalized = value.trim().toLowerCase();
    for (const unitName of Object.values(UnitName)) {
      if (typeof unitName === "string" && unitName === normalized) {
        return unitName;
      }
    }
    throw new Error(`invalid unit name: ${String(value)}`);
  },
});

const Direction = Object.freeze({
  UP: "up",
  DOWN: "down",
  LEFT: "left",
  RIGHT: "right",
  parse(value) {
    if (typeof value !== "string") {
      throw new Error(`invalid direction: ${String(value)}`);
    }
    const normalized = value.trim().toLowerCase();
    for (const direction of Object.values(Direction)) {
      if (typeof direction === "string" && direction === normalized) {
        return direction;
      }
    }
    throw new Error(`invalid direction: ${String(value)}`);
  },
  deltaX(direction) {
    const parsedDirection = Direction.parse(direction);
    if (parsedDirection === Direction.LEFT) {
      return -1;
    }
    if (parsedDirection === Direction.RIGHT) {
      return 1;
    }
    return 0;
  },
  deltaY(direction) {
    const parsedDirection = Direction.parse(direction);
    if (parsedDirection === Direction.UP) {
      return -1;
    }
    if (parsedDirection === Direction.DOWN) {
      return 1;
    }
    return 0;
  },
  opposite(direction) {
    const parsedDirection = Direction.parse(direction);
    if (parsedDirection === Direction.UP) {
      return Direction.DOWN;
    }
    if (parsedDirection === Direction.DOWN) {
      return Direction.UP;
    }
    if (parsedDirection === Direction.LEFT) {
      return Direction.RIGHT;
    }
    return Direction.LEFT;
  },
  apply(direction, position) {
    const parsedDirection = Direction.parse(direction);
    return new Position(
      position.x + Direction.deltaX(parsedDirection),
      position.y + Direction.deltaY(parsedDirection)
    );
  },
});

const ActionKind = Object.freeze({
  MOVE: "move",
  ATTACK: "attack",
  PUSH: "push",
  PULL: "pull",
  EXPLOSION: "explosion",
  PASS: "pass",
  parse(value) {
    if (typeof value !== "string") {
      throw new Error(`invalid action kind: ${String(value)}`);
    }
    const normalized = value.trim().toLowerCase();
    for (const actionKind of Object.values(ActionKind)) {
      if (typeof actionKind === "string" && actionKind === normalized) {
        return actionKind;
      }
    }
    throw new Error(`invalid action kind: ${String(value)}`);
  },
});

class Position {
  constructor(x, y) {
    this.x = x;
    this.y = y;
    Object.freeze(this);
  }

  moved(direction) {
    return Direction.apply(direction, this);
  }

  isValid() {
    return isValidPosition(this);
  }

  directionTo(other) {
    const deltaX = other.x - this.x;
    const deltaY = other.y - this.y;
    for (const direction of [
      Direction.UP,
      Direction.DOWN,
      Direction.LEFT,
      Direction.RIGHT,
    ]) {
      if (
        Direction.deltaX(direction) === deltaX &&
        Direction.deltaY(direction) === deltaY
      ) {
        return direction;
      }
    }
    return null;
  }

  equals(other) {
    return other instanceof Position && this.x === other.x && this.y === other.y;
  }

  toString() {
    return `Position(${this.x}, ${this.y})`;
  }
}

const GOAL_POSITIONS = Object.freeze([
  new Position(12, 2),
  new Position(12, 3),
  new Position(12, 4),
]);
const SPAWN_POSITIONS = Object.freeze([
  new Position(0, 2),
  new Position(0, 3),
  new Position(0, 4),
]);

const ALLOWED_ACTIONS_BY_UNIT = new Map([
  [UnitName.TH, new Set([ActionKind.MOVE, ActionKind.PASS])],
  [
    UnitName.TW0,
    new Set([ActionKind.MOVE, ActionKind.ATTACK, ActionKind.PASS]),
  ],
  [
    UnitName.TW1,
    new Set([ActionKind.MOVE, ActionKind.ATTACK, ActionKind.PASS]),
  ],
  [
    UnitName.LA,
    new Set([ActionKind.MOVE, ActionKind.ATTACK, ActionKind.PASS]),
  ],
  [
    UnitName.PU,
    new Set([
      ActionKind.MOVE,
      ActionKind.ATTACK,
      ActionKind.PULL,
      ActionKind.PASS,
    ]),
  ],
  [
    UnitName.TA,
    new Set([
      ActionKind.MOVE,
      ActionKind.ATTACK,
      ActionKind.PUSH,
      ActionKind.PASS,
    ]),
  ],
  [
    UnitName.MA,
    new Set([
      ActionKind.MOVE,
      ActionKind.ATTACK,
      ActionKind.EXPLOSION,
      ActionKind.PASS,
    ]),
  ],
]);

class Action {
  constructor(kind, options = {}) {
    const parsedKind = ActionKind.parse(kind);
    const direction = options.direction ?? null;
    const position = options.position ?? null;

    if (parsedKind === ActionKind.PASS) {
      if (direction !== null) {
        throw new Error("pass does not take a direction");
      }
      if (position !== null) {
        throw new Error("pass does not take a position");
      }
    } else if (parsedKind === ActionKind.EXPLOSION) {
      if (direction !== null) {
        throw new Error("explosion does not take a direction");
      }
      if (!(position instanceof Position)) {
        throw new Error("explosion requires a Position");
      }
    } else {
      if (position !== null) {
        throw new Error(`${parsedKind} does not take a position`);
      }
      if (direction === null) {
        throw new Error(`${parsedKind} requires a Direction`);
      }
    }

    this.kind = parsedKind;
    this.direction =
      parsedKind === ActionKind.EXPLOSION || parsedKind === ActionKind.PASS
        ? null
        : Direction.parse(direction);
    this.position = parsedKind === ActionKind.EXPLOSION ? position : null;
    Object.freeze(this);
  }

  static move(direction) {
    return new Action(ActionKind.MOVE, { direction });
  }

  static attack(direction) {
    return new Action(ActionKind.ATTACK, { direction });
  }

  static push(direction) {
    return new Action(ActionKind.PUSH, { direction });
  }

  static pull(direction) {
    return new Action(ActionKind.PULL, { direction });
  }

  static explosion(position) {
    if (!(position instanceof Position)) {
      throw new TypeError("explosion requires a Position");
    }
    return new Action(ActionKind.EXPLOSION, { position });
  }

  static pass() {
    return new Action(ActionKind.PASS);
  }

  toCommand(unitName) {
    const parsedUnitName = UnitName.parse(unitName);
    const allowedActions = ALLOWED_ACTIONS_BY_UNIT.get(parsedUnitName);
    if (!allowedActions.has(this.kind)) {
      throw new Error(
        `unit ${JSON.stringify(parsedUnitName)} cannot perform action ${JSON.stringify(this.kind)}`
      );
    }

    if (this.kind === ActionKind.PASS) {
      return "pass";
    }
    if (this.kind === ActionKind.EXPLOSION) {
      return `explosion ${this.position.x} ${this.position.y}`;
    }
    return `${this.kind} ${this.direction}`;
  }
}

class ExplosionMarker {
  constructor(side, remainingTurns) {
    this.side = Side.parse(side);
    this.remainingTurns = remainingTurns;
    Object.freeze(this);
  }
}

class Unit {
  constructor(name, side, hp, position, isMine) {
    this.name = UnitName.parse(name);
    this.side = Side.parse(side);
    this.hp = hp;
    this.position = position;
    this.isMine = isMine;
    Object.freeze(this);
  }

  get x() {
    return this.position.x;
  }

  get y() {
    return this.position.y;
  }

  get isEnemy() {
    return !this.isMine;
  }
}

class Path {
  constructor(origin, steps) {
    this.origin = origin;
    this.steps = Object.freeze([...steps]);
    Object.freeze(this);
  }

  get nextStep() {
    if (this.steps.length === 0) {
      return null;
    }
    return this.steps[0];
  }

  get nextDirection() {
    const nextStep = this.nextStep;
    if (nextStep === null) {
      return null;
    }
    return this.origin.directionTo(nextStep);
  }

  get destination() {
    if (this.steps.length === 0) {
      return null;
    }
    return this.steps[this.steps.length - 1];
  }

  get length() {
    return this.steps.length;
  }

  [Symbol.iterator]() {
    return this.steps[Symbol.iterator]();
  }
}

class GameState {
  constructor(mySide, rows) {
    this.mySide = Side.parse(mySide);
    if (rows.length !== BOARD_ROWS) {
      throw new Error(`expected ${BOARD_ROWS} board rows, got ${rows.length}`);
    }

    this._units = [];
    this._unitsByPosition = new Map();
    this._markersByPosition = new Map();

    rows.forEach((row, y) => {
      if (row.length !== BOARD_COLS) {
        throw new Error(
          `expected ${BOARD_COLS} cells in row ${y}, got ${row.length}`
        );
      }
      row.forEach((cellText, x) => {
        this._parseCell(new Position(x, y), cellText);
      });
    });
  }

  get width() {
    return BOARD_COLS;
  }

  get height() {
    return BOARD_ROWS;
  }

  units() {
    return [...this._units];
  }

  myUnits() {
    return this._units.filter((unit) => unit.isMine);
  }

  enemyUnits() {
    return this._units.filter((unit) => unit.isEnemy);
  }

  unitAt(position) {
    return this._unitsByPosition.get(positionKey(position)) ?? null;
  }

  myUnit(name) {
    const parsedName = UnitName.parse(name);
    return (
      this._units.find((unit) => unit.isMine && unit.name === parsedName) ?? null
    );
  }

  enemyUnit(name) {
    const parsedName = UnitName.parse(name);
    return (
      this._units.find((unit) => unit.isEnemy && unit.name === parsedName) ??
      null
    );
  }

  explosionMarkersAt(position) {
    return this._markersByPosition.get(positionKey(position)) ?? [];
  }

  isValidPosition(position) {
    return isValidPosition(position);
  }

  canMove(unit, direction) {
    const target = unit.position.moved(direction);
    if (!target.isValid()) {
      return false;
    }
    return this.unitAt(target) === null;
  }

  firstUnitInDirection(
    origin,
    direction,
    minDistance = 1,
    maxDistance = 1
  ) {
    const originPosition = resolvePosition(origin);
    const parsedDirection = Direction.parse(direction);
    if (minDistance < 1 || maxDistance < minDistance) {
      throw new Error(
        `invalid distance range: ${minDistance}..${maxDistance}`
      );
    }

    for (let distance = minDistance; distance <= maxDistance; distance += 1) {
      const position = new Position(
        originPosition.x + Direction.deltaX(parsedDirection) * distance,
        originPosition.y + Direction.deltaY(parsedDirection) * distance
      );
      if (!position.isValid()) {
        break;
      }
      const unit = this.unitAt(position);
      if (unit !== null) {
        return unit;
      }
    }
    return null;
  }

  attackTargets(unit, direction) {
    const parsedDirection = Direction.parse(direction);
    const deltaX = Direction.deltaX(parsedDirection);
    const deltaY = Direction.deltaY(parsedDirection);
    let positions;

    if (unit.name === UnitName.LA) {
      const perpendicularX = deltaY;
      const perpendicularY = -deltaX;
      const center = new Position(unit.x + deltaX, unit.y + deltaY);
      positions = [
        center,
        new Position(unit.x + 2 * deltaX, unit.y + 2 * deltaY),
        new Position(
          center.x + perpendicularX,
          center.y + perpendicularY
        ),
        new Position(
          center.x - perpendicularX,
          center.y - perpendicularY
        ),
      ];
    } else {
      positions = [new Position(unit.x + deltaX, unit.y + deltaY)];
    }

    const targets = [];
    for (const position of positions) {
      if (!position.isValid()) {
        continue;
      }
      const target = this.unitAt(position);
      if (target !== null) {
        targets.push(target);
      }
    }
    return targets;
  }

  explosionCells(center) {
    const cells = [];
    for (let offsetY = -1; offsetY <= 1; offsetY += 1) {
      for (let offsetX = -1; offsetX <= 1; offsetX += 1) {
        const cell = new Position(center.x + offsetX, center.y + offsetY);
        if (cell.isValid()) {
          cells.push(cell);
        }
      }
    }
    return cells;
  }

  explosionTargets(center) {
    const targets = [];
    for (const cell of this.explosionCells(center)) {
      const unit = this.unitAt(cell);
      if (unit !== null) {
        targets.push(unit);
      }
    }
    return targets;
  }

  findPath(start, goals) {
    const startPosition = resolvePosition(start);
    const goalKeys = new Set(
      [...goals].map((goal) => positionKey(resolvePosition(goal)))
    );
    if (goalKeys.has(positionKey(startPosition))) {
      return new Path(startPosition, []);
    }

    const cameFrom = new Map([[positionKey(startPosition), null]]);
    const queue = [startPosition];
    let queueIndex = 0;

    while (queueIndex < queue.length) {
      const current = queue[queueIndex];
      queueIndex += 1;
      for (const direction of [
        Direction.UP,
        Direction.DOWN,
        Direction.LEFT,
        Direction.RIGHT,
      ]) {
        const nextPosition = directionApply(direction, current);
        const nextKey = positionKey(nextPosition);
        if (cameFrom.has(nextKey)) {
          continue;
        }
        if (!nextPosition.isValid()) {
          continue;
        }
        if (this.unitAt(nextPosition) !== null) {
          continue;
        }

        cameFrom.set(nextKey, current);
        if (goalKeys.has(nextKey)) {
          return new Path(
            startPosition,
            reconstructPath(cameFrom, nextPosition)
          );
        }
        queue.push(nextPosition);
      }
    }

    return null;
  }

  shortestPathToGoal(start) {
    return this.findPath(start, GOAL_POSITIONS);
  }

  _parseCell(position, cellText) {
    const segments = cellText.split("|");
    const base = segments[0];

    if (base !== "#") {
      const parts = base.split("_");
      if (parts.length !== 3) {
        throw new Error(
          `invalid cell text at ${position}: ${JSON.stringify(cellText)}`
        );
      }
      const [nameText, sideText, hpText] = parts;
      const parsedHp = Number(hpText);
      if (!Number.isInteger(parsedHp)) {
        throw new Error(
          `invalid unit hp at ${position}: ${JSON.stringify(hpText)}`
        );
      }
      const unitName = UnitName.parse(nameText);
      const side = Side.parse(sideText);
      const unit = new Unit(
        unitName,
        side,
        parsedHp,
        position,
        side === this.mySide
      );
      this._units.push(unit);
      this._unitsByPosition.set(positionKey(position), unit);
    }

    const markers = [];
    for (const segment of segments.slice(1)) {
      const markerParts = segment.split("_");
      if (markerParts.length !== 3 || markerParts[0] !== "e") {
        throw new Error(
          `invalid spell marker at ${position}: ${JSON.stringify(cellText)}`
        );
      }
      const remainingTurns = Number(markerParts[2]);
      if (!Number.isInteger(remainingTurns)) {
        throw new Error(
          `invalid spell marker count at ${position}: ${JSON.stringify(segment)}`
        );
      }
      markers.push(new ExplosionMarker(markerParts[1], remainingTurns));
    }
    if (markers.length > 0) {
      this._markersByPosition.set(positionKey(position), markers);
    }
  }
}

class Bot {
  chooseUnits() {
    throw new Error("chooseUnits() must return 3 unit codes");
  }

  onAction(state, unit) {
    throw new Error("onAction() must return an Action");
  }

  log(...values) {
    const errorOutput = this._errorOutput ?? process.stderr;
    errorOutput.write(`${values.map(String).join(" ")}\n`);
  }

  async run(options = {}) {
    const input = options.input ?? process.stdin;
    const output = options.output ?? process.stdout;
    const errorOutput = options.errorOutput ?? process.stderr;
    this._errorOutput = errorOutput;

    const reader = readline.createInterface({
      input,
      crlfDelay: Infinity,
    });
    const iterator = reader[Symbol.asyncIterator]();
    const readLine = async () => {
      const result = await iterator.next();
      return result.done ? null : result.value;
    };

    try {
      const initLine = await readLine();
      if (initLine === null) {
        return;
      }
      const mySide = parseInitRequest(initLine.trim());

      const selectedUnits = withStdoutRedirected(
        () => this.chooseUnits(),
        errorOutput
      ).map((unitCode) => UnitCode.parse(unitCode));
      validateUnitSelection(selectedUnits);
      output.write(`${selectedUnits.join(" ")}\n`);

      while (true) {
        const requestLine = await readLine();
        if (requestLine === null) {
          return;
        }
        const requestedName = parseRequestedUnit(requestLine.trim());

        const boardRows = [];
        for (let rowIndex = 0; rowIndex < BOARD_ROWS; rowIndex += 1) {
          const boardLine = await readLine();
          if (boardLine === null) {
            return;
          }
          boardRows.push(splitWhitespace(boardLine));
        }

        const state = new GameState(mySide, boardRows);
        const requestedUnit = state.myUnit(requestedName);
        if (requestedUnit === null) {
          throw new Error(
            `requested unit ${JSON.stringify(requestedName)} was not found on the board`
          );
        }

        const action = withStdoutRedirected(
          () => this.onAction(state, requestedUnit),
          errorOutput
        );
        if (!(action instanceof Action)) {
          throw new TypeError(
            `onAction() must return Action, got ${typeof action}`
          );
        }

        output.write(`${action.toCommand(requestedUnit.name)}\n`);
      }
    } finally {
      reader.close();
    }
  }
}

function isValidPosition(position) {
  if (position.x < 0 || position.x >= BOARD_COLS) {
    return false;
  }
  if (position.y < 0 || position.y >= BOARD_ROWS) {
    return false;
  }
  if (position.x === 0 || position.x === BOARD_COLS - 1) {
    return position.y >= 2 && position.y <= 4;
  }
  return true;
}

function positionKey(position) {
  return `${position.x},${position.y}`;
}

function resolvePosition(origin) {
  if (origin instanceof Unit) {
    return origin.position;
  }
  if (origin instanceof Position) {
    return origin;
  }
  throw new TypeError(
    `expected Unit or Position, got ${origin === null ? "null" : typeof origin}`
  );
}

function reconstructPath(cameFrom, goal) {
  const path = [];
  let current = goal;
  while (current !== null) {
    path.push(current);
    current = cameFrom.get(positionKey(current));
  }
  path.reverse();
  return path.slice(1);
}

function validateUnitSelection(selectedUnits) {
  if (selectedUnits.length !== 3) {
    throw new Error(
      `chooseUnits() must return exactly 3 unit codes, got ${selectedUnits.length}`
    );
  }
  if (new Set(selectedUnits).size !== 3) {
    throw new Error(
      `chooseUnits() returned duplicate units: ${JSON.stringify(selectedUnits)}`
    );
  }
}

function parseInitRequest(initRequest) {
  const parts = splitWhitespace(initRequest);
  if (parts.length !== 2 || parts[0] !== "init") {
    throw new Error(
      `expected init request, got ${JSON.stringify(initRequest)}`
    );
  }
  return Side.parse(parts[1]);
}

function parseRequestedUnit(requestedUnit) {
  return UnitName.parse(requestedUnit);
}

function splitWhitespace(line) {
  const trimmed = line.trim();
  if (trimmed === "") {
    return [];
  }
  return trimmed.split(/\s+/);
}

function directionApply(direction, position) {
  return Direction.apply(direction, position);
}

function withStdoutRedirected(callback, errorOutput) {
  const originalWrite = process.stdout.write;
  process.stdout.write = (...args) => errorOutput.write(...args);
  try {
    return callback();
  } finally {
    process.stdout.write = originalWrite;
  }
}

module.exports = {
  Action,
  ActionKind,
  BOARD_COLS,
  BOARD_ROWS,
  Bot,
  Direction,
  ExplosionMarker,
  GOAL_POSITIONS,
  GameState,
  Path,
  Position,
  SPAWN_POSITIONS,
  Side,
  Unit,
  UnitCode,
  UnitName,
  isValidPosition,
};
