//! Algorithm Battle Game Rust Bot SDK.
//!
//! The judge injects this file as `/workspace/abg.rs` next to your `main.rs`.
//! Compile your bot with `rustc --edition=2021 -O -o main main.rs`.
//!
//! Only the Rust standard library is used. The SDK owns `stdout`; use
//! `eprintln!` or `Bot::log` for debugging (the judge captures up to 64 KiB of
//! `stderr` per player).
//!
//! Model weights can be embedded directly in the bot source as a base64 string
//! and decoded with [`decode_base64`], [`decode_weights_f32`] or
//! [`decode_weights_f64`] without any external crate.

#![allow(dead_code)]

use std::collections::{HashMap, VecDeque};
use std::io::{self, BufRead, Write};

pub const BOARD_COLS: i32 = 13;
pub const BOARD_ROWS: i32 = 7;

// === === === === === === === === === === === === === === === === === === === === === === ===
// Enums and value objects
// === === === === === === === === === === === === === === === === === === === === === === ===

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum Side {
    Blue,
    Red,
}

impl Side {
    pub fn as_str(self) -> &'static str {
        match self {
            Side::Blue => "b",
            Side::Red => "r",
        }
    }

    pub fn parse(value: &str) -> Result<Self, String> {
        match value.trim().to_ascii_lowercase().as_str() {
            "b" => Ok(Side::Blue),
            "r" => Ok(Side::Red),
            _ => Err(format!("invalid side: {value:?}")),
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum UnitCode {
    Th,
    Tw,
    La,
    Pu,
    Ta,
    Ma,
}

impl UnitCode {
    pub fn as_str(self) -> &'static str {
        match self {
            UnitCode::Th => "th",
            UnitCode::Tw => "tw",
            UnitCode::La => "la",
            UnitCode::Pu => "pu",
            UnitCode::Ta => "ta",
            UnitCode::Ma => "ma",
        }
    }

    pub fn parse(value: &str) -> Result<Self, String> {
        match value.trim().to_ascii_lowercase().as_str() {
            "th" => Ok(UnitCode::Th),
            "tw" => Ok(UnitCode::Tw),
            "la" => Ok(UnitCode::La),
            "pu" => Ok(UnitCode::Pu),
            "ta" => Ok(UnitCode::Ta),
            "ma" => Ok(UnitCode::Ma),
            _ => Err(format!("invalid unit code: {value:?}")),
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum UnitName {
    Th,
    Tw0,
    Tw1,
    La,
    Pu,
    Ta,
    Ma,
}

impl UnitName {
    pub fn as_str(self) -> &'static str {
        match self {
            UnitName::Th => "th",
            UnitName::Tw0 => "tw0",
            UnitName::Tw1 => "tw1",
            UnitName::La => "la",
            UnitName::Pu => "pu",
            UnitName::Ta => "ta",
            UnitName::Ma => "ma",
        }
    }

    pub fn parse(value: &str) -> Result<Self, String> {
        match value.trim().to_ascii_lowercase().as_str() {
            "th" => Ok(UnitName::Th),
            "tw0" => Ok(UnitName::Tw0),
            "tw1" => Ok(UnitName::Tw1),
            "la" => Ok(UnitName::La),
            "pu" => Ok(UnitName::Pu),
            "ta" => Ok(UnitName::Ta),
            "ma" => Ok(UnitName::Ma),
            _ => Err(format!("invalid unit name: {value:?}")),
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum Direction {
    Up,
    Down,
    Left,
    Right,
}

impl Direction {
    pub fn as_str(self) -> &'static str {
        match self {
            Direction::Up => "up",
            Direction::Down => "down",
            Direction::Left => "left",
            Direction::Right => "right",
        }
    }

    pub fn parse(value: &str) -> Result<Self, String> {
        match value.trim().to_ascii_lowercase().as_str() {
            "up" => Ok(Direction::Up),
            "down" => Ok(Direction::Down),
            "left" => Ok(Direction::Left),
            "right" => Ok(Direction::Right),
            _ => Err(format!("invalid direction: {value:?}")),
        }
    }

    pub fn delta_x(self) -> i32 {
        match self {
            Direction::Left => -1,
            Direction::Right => 1,
            _ => 0,
        }
    }

    pub fn delta_y(self) -> i32 {
        match self {
            Direction::Up => -1,
            Direction::Down => 1,
            _ => 0,
        }
    }

    pub fn opposite(self) -> Direction {
        match self {
            Direction::Up => Direction::Down,
            Direction::Down => Direction::Up,
            Direction::Left => Direction::Right,
            Direction::Right => Direction::Left,
        }
    }

    pub fn apply(self, position: Position) -> Position {
        Position::new(position.x + self.delta_x(), position.y + self.delta_y())
    }
}

pub const ALL_DIRECTIONS: [Direction; 4] = [
    Direction::Up,
    Direction::Down,
    Direction::Left,
    Direction::Right,
];

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum ActionKind {
    Move,
    Attack,
    Push,
    Pull,
    Explosion,
    Pass,
}

impl ActionKind {
    pub fn as_str(self) -> &'static str {
        match self {
            ActionKind::Move => "move",
            ActionKind::Attack => "attack",
            ActionKind::Push => "push",
            ActionKind::Pull => "pull",
            ActionKind::Explosion => "explosion",
            ActionKind::Pass => "pass",
        }
    }

    pub fn parse(value: &str) -> Result<Self, String> {
        match value.trim().to_ascii_lowercase().as_str() {
            "move" => Ok(ActionKind::Move),
            "attack" => Ok(ActionKind::Attack),
            "push" => Ok(ActionKind::Push),
            "pull" => Ok(ActionKind::Pull),
            "explosion" => Ok(ActionKind::Explosion),
            "pass" => Ok(ActionKind::Pass),
            _ => Err(format!("invalid action kind: {value:?}")),
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, PartialOrd, Ord)]
pub struct Position {
    pub x: i32,
    pub y: i32,
}

impl Position {
    pub const fn new(x: i32, y: i32) -> Self {
        Position { x, y }
    }

    pub fn moved(self, direction: Direction) -> Position {
        direction.apply(self)
    }

    pub fn is_valid(self) -> bool {
        is_valid_position(self)
    }

    pub fn direction_to(self, other: Position) -> Option<Direction> {
        let delta_x = other.x - self.x;
        let delta_y = other.y - self.y;
        for direction in ALL_DIRECTIONS {
            if direction.delta_x() == delta_x && direction.delta_y() == delta_y {
                return Some(direction);
            }
        }
        None
    }
}

pub const GOAL_POSITIONS: [Position; 3] = [
    Position::new(12, 2),
    Position::new(12, 3),
    Position::new(12, 4),
];
pub const SPAWN_POSITIONS: [Position; 3] = [
    Position::new(0, 2),
    Position::new(0, 3),
    Position::new(0, 4),
];

pub fn is_valid_position(position: Position) -> bool {
    if position.x < 0 || position.x >= BOARD_COLS {
        return false;
    }
    if position.y < 0 || position.y >= BOARD_ROWS {
        return false;
    }
    if position.x == 0 || position.x == BOARD_COLS - 1 {
        return (2..=4).contains(&position.y);
    }
    true
}

fn is_action_allowed(unit_name: UnitName, action_kind: ActionKind) -> bool {
    if action_kind == ActionKind::Pass {
        return true;
    }
    match unit_name {
        UnitName::Th => action_kind == ActionKind::Move,
        UnitName::Tw0 | UnitName::Tw1 | UnitName::La => {
            matches!(action_kind, ActionKind::Move | ActionKind::Attack)
        }
        UnitName::Pu => matches!(
            action_kind,
            ActionKind::Move | ActionKind::Attack | ActionKind::Pull
        ),
        UnitName::Ta => matches!(
            action_kind,
            ActionKind::Move | ActionKind::Attack | ActionKind::Push
        ),
        UnitName::Ma => matches!(
            action_kind,
            ActionKind::Move | ActionKind::Attack | ActionKind::Explosion
        ),
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct Action {
    kind: ActionKind,
    direction: Option<Direction>,
    position: Option<Position>,
}

impl Action {
    // `move` is a Rust keyword, so the constructor is named `move_`.
    pub fn move_(direction: Direction) -> Action {
        Action {
            kind: ActionKind::Move,
            direction: Some(direction),
            position: None,
        }
    }

    pub fn attack(direction: Direction) -> Action {
        Action {
            kind: ActionKind::Attack,
            direction: Some(direction),
            position: None,
        }
    }

    pub fn push(direction: Direction) -> Action {
        Action {
            kind: ActionKind::Push,
            direction: Some(direction),
            position: None,
        }
    }

    pub fn pull(direction: Direction) -> Action {
        Action {
            kind: ActionKind::Pull,
            direction: Some(direction),
            position: None,
        }
    }

    pub fn explosion(position: Position) -> Action {
        Action {
            kind: ActionKind::Explosion,
            direction: None,
            position: Some(position),
        }
    }

    pub fn pass() -> Action {
        Action {
            kind: ActionKind::Pass,
            direction: None,
            position: None,
        }
    }

    pub fn kind(&self) -> ActionKind {
        self.kind
    }

    pub fn direction(&self) -> Option<Direction> {
        self.direction
    }

    pub fn position(&self) -> Option<Position> {
        self.position
    }

    pub fn to_command(&self, unit_name: UnitName) -> Result<String, String> {
        if !is_action_allowed(unit_name, self.kind) {
            return Err(format!(
                "unit {:?} cannot perform action {:?}",
                unit_name, self.kind
            ));
        }

        match self.kind {
            ActionKind::Pass => Ok("pass".to_string()),
            ActionKind::Explosion => {
                let position = self
                    .position
                    .ok_or_else(|| "explosion requires a position".to_string())?;
                Ok(format!("explosion {} {}", position.x, position.y))
            }
            _ => {
                let direction = self
                    .direction
                    .ok_or_else(|| format!("{} requires a direction", self.kind.as_str()))?;
                Ok(format!("{} {}", self.kind.as_str(), direction.as_str()))
            }
        }
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub struct ExplosionMarker {
    pub side: Side,
    pub remaining_turns: i32,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Unit {
    pub name: UnitName,
    pub side: Side,
    pub hp: i32,
    pub position: Position,
    pub is_mine: bool,
}

impl Unit {
    pub fn x(&self) -> i32 {
        self.position.x
    }

    pub fn y(&self) -> i32 {
        self.position.y
    }

    pub fn is_enemy(&self) -> bool {
        !self.is_mine
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Path {
    pub origin: Position,
    pub steps: Vec<Position>,
}

impl Path {
    pub fn next_step(&self) -> Option<Position> {
        self.steps.first().copied()
    }

    pub fn next_direction(&self) -> Option<Direction> {
        self.next_step()
            .and_then(|next_step| self.origin.direction_to(next_step))
    }

    pub fn destination(&self) -> Option<Position> {
        self.steps.last().copied()
    }

    pub fn length(&self) -> usize {
        self.steps.len()
    }

    pub fn is_empty(&self) -> bool {
        self.steps.is_empty()
    }

    pub fn iter(&self) -> std::slice::Iter<'_, Position> {
        self.steps.iter()
    }
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Game state
// === === === === === === === === === === === === === === === === === === === === === === ===

#[derive(Debug, Clone)]
pub struct GameState {
    pub my_side: Side,
    units: Vec<Unit>,
    markers: HashMap<Position, Vec<ExplosionMarker>>,
}

impl GameState {
    pub fn from_rows(my_side: Side, rows: &[Vec<String>]) -> Result<Self, String> {
        if rows.len() != BOARD_ROWS as usize {
            return Err(format!(
                "expected {} board rows, got {}",
                BOARD_ROWS,
                rows.len()
            ));
        }

        let mut units = Vec::new();
        let mut markers = HashMap::new();

        for (y, row) in rows.iter().enumerate() {
            if row.len() != BOARD_COLS as usize {
                return Err(format!(
                    "expected {} cells in row {}, got {}",
                    BOARD_COLS,
                    y,
                    row.len()
                ));
            }
            for (x, cell_text) in row.iter().enumerate() {
                let position = Position::new(x as i32, y as i32);
                let mut segments = cell_text.split('|');
                let base = segments.next().unwrap_or("");
                if base != "#" {
                    let parts: Vec<&str> = base.split('_').collect();
                    if parts.len() != 3 {
                        return Err(format!(
                            "invalid cell text at {position:?}: {cell_text:?}"
                        ));
                    }
                    let parsed_hp = parts[2]
                        .parse::<i32>()
                        .map_err(|_| format!("invalid unit hp at {position:?}: {:?}", parts[2]))?;
                    let unit_name = UnitName::parse(parts[0])?;
                    let side = Side::parse(parts[1])?;
                    units.push(Unit {
                        name: unit_name,
                        side,
                        hp: parsed_hp,
                        position,
                        is_mine: side == my_side,
                    });
                }

                let mut cell_markers = Vec::new();
                for segment in segments {
                    let marker_parts: Vec<&str> = segment.split('_').collect();
                    if marker_parts.len() != 3 || marker_parts[0] != "e" {
                        return Err(format!(
                            "invalid spell marker at {position:?}: {cell_text:?}"
                        ));
                    }
                    let remaining_turns = marker_parts[2].parse::<i32>().map_err(|_| {
                        format!(
                            "invalid spell marker count at {position:?}: {segment:?}"
                        )
                    })?;
                    cell_markers.push(ExplosionMarker {
                        side: Side::parse(marker_parts[1])?,
                        remaining_turns,
                    });
                }
                if !cell_markers.is_empty() {
                    markers.insert(position, cell_markers);
                }
            }
        }

        Ok(GameState {
            my_side,
            units,
            markers,
        })
    }

    pub fn width(&self) -> i32 {
        BOARD_COLS
    }

    pub fn height(&self) -> i32 {
        BOARD_ROWS
    }

    pub fn units(&self) -> &[Unit] {
        &self.units
    }

    pub fn my_units(&self) -> Vec<&Unit> {
        self.units.iter().filter(|unit| unit.is_mine).collect()
    }

    pub fn enemy_units(&self) -> Vec<&Unit> {
        self.units.iter().filter(|unit| unit.is_enemy()).collect()
    }

    pub fn unit_at(&self, position: Position) -> Option<&Unit> {
        self.units.iter().find(|unit| unit.position == position)
    }

    pub fn my_unit(&self, name: UnitName) -> Option<&Unit> {
        self.units
            .iter()
            .find(|unit| unit.is_mine && unit.name == name)
    }

    pub fn enemy_unit(&self, name: UnitName) -> Option<&Unit> {
        self.units
            .iter()
            .find(|unit| unit.is_enemy() && unit.name == name)
    }

    pub fn explosion_markers_at(&self, position: Position) -> &[ExplosionMarker] {
        self.markers
            .get(&position)
            .map(Vec::as_slice)
            .unwrap_or(&[])
    }

    pub fn is_valid_position(&self, position: Position) -> bool {
        is_valid_position(position)
    }

    pub fn can_move(&self, unit: &Unit, direction: Direction) -> bool {
        let target = unit.position.moved(direction);
        target.is_valid() && self.unit_at(target).is_none()
    }

    pub fn first_unit_in_direction(
        &self,
        origin: Position,
        direction: Direction,
        min_distance: i32,
        max_distance: i32,
    ) -> Result<Option<&Unit>, String> {
        if min_distance < 1 || max_distance < min_distance {
            return Err(format!(
                "invalid distance range: {min_distance}..{max_distance}"
            ));
        }

        for distance in min_distance..=max_distance {
            let position = Position::new(
                origin.x + direction.delta_x() * distance,
                origin.y + direction.delta_y() * distance,
            );
            if !position.is_valid() {
                break;
            }
            if let Some(unit) = self.unit_at(position) {
                return Ok(Some(unit));
            }
        }
        Ok(None)
    }

    pub fn attack_targets(&self, unit: &Unit, direction: Direction) -> Vec<&Unit> {
        let delta_x = direction.delta_x();
        let delta_y = direction.delta_y();
        let positions = if unit.name == UnitName::La {
            let perpendicular_x = delta_y;
            let perpendicular_y = -delta_x;
            let center = Position::new(unit.x() + delta_x, unit.y() + delta_y);
            vec![
                center,
                Position::new(unit.x() + 2 * delta_x, unit.y() + 2 * delta_y),
                Position::new(
                    center.x + perpendicular_x,
                    center.y + perpendicular_y,
                ),
                Position::new(
                    center.x - perpendicular_x,
                    center.y - perpendicular_y,
                ),
            ]
        } else {
            vec![Position::new(unit.x() + delta_x, unit.y() + delta_y)]
        };

        let mut targets = Vec::new();
        for position in positions {
            if !position.is_valid() {
                continue;
            }
            if let Some(target) = self.unit_at(position) {
                targets.push(target);
            }
        }
        targets
    }

    pub fn explosion_cells(&self, center: Position) -> Vec<Position> {
        let mut cells = Vec::new();
        for offset_y in -1..=1 {
            for offset_x in -1..=1 {
                let cell = Position::new(center.x + offset_x, center.y + offset_y);
                if cell.is_valid() {
                    cells.push(cell);
                }
            }
        }
        cells
    }

    pub fn explosion_targets(&self, center: Position) -> Vec<&Unit> {
        self.explosion_cells(center)
            .into_iter()
            .filter_map(|cell| self.unit_at(cell))
            .collect()
    }

    pub fn find_path(&self, start: Position, goals: &[Position]) -> Option<Path> {
        if goals.iter().any(|goal| *goal == start) {
            return Some(Path {
                origin: start,
                steps: Vec::new(),
            });
        }

        let mut came_from: HashMap<Position, Option<Position>> = HashMap::new();
        came_from.insert(start, None);
        let mut queue = VecDeque::new();
        queue.push_back(start);

        while let Some(current) = queue.pop_front() {
            for direction in ALL_DIRECTIONS {
                let next = current.moved(direction);
                if came_from.contains_key(&next) || !next.is_valid() {
                    continue;
                }
                if self.unit_at(next).is_some() {
                    continue;
                }

                came_from.insert(next, Some(current));
                if goals.iter().any(|goal| *goal == next) {
                    return Some(Path {
                        origin: start,
                        steps: reconstruct_path(&came_from, start, next),
                    });
                }
                queue.push_back(next);
            }
        }
        None
    }

    pub fn shortest_path_to_goal(&self, start: Position) -> Option<Path> {
        self.find_path(start, &GOAL_POSITIONS)
    }
}

fn reconstruct_path(
    came_from: &HashMap<Position, Option<Position>>,
    start: Position,
    goal: Position,
) -> Vec<Position> {
    let mut steps = vec![goal];
    let mut current = came_from.get(&goal).copied().flatten();
    while let Some(position) = current {
        if position == start {
            break;
        }
        steps.push(position);
        current = came_from.get(&position).copied().flatten();
    }
    steps.reverse();
    steps
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Bot runtime
// === === === === === === === === === === === === === === === === === === === === === === ===

pub trait Bot: Sized {
    fn choose_units(&mut self) -> Vec<UnitCode>;

    fn on_action(&mut self, state: &GameState, unit: &Unit) -> Action;

    fn log(&self, message: &str) {
        eprintln!("{message}");
    }

    fn run(&mut self) -> Result<(), String> {
        let stdin = io::stdin();
        let mut lines = stdin.lock().lines();
        let stdout = io::stdout();
        let mut output = stdout.lock();

        let init_line = match lines.next() {
            Some(Ok(line)) => line,
            Some(Err(error)) => return Err(format!("read stdin: {error}")),
            None => return Ok(()),
        };
        let my_side = parse_init_request(init_line.trim())?;

        let selected_units = self.choose_units();
        validate_unit_selection(&selected_units)?;
        let selection_command = selected_units
            .iter()
            .map(|unit_code| unit_code.as_str())
            .collect::<Vec<_>>()
            .join(" ");
        writeln!(output, "{selection_command}").map_err(|error| format!("write stdout: {error}"))?;
        output.flush().map_err(|error| format!("flush stdout: {error}"))?;

        loop {
            let request_line = match lines.next() {
                Some(Ok(line)) => line,
                Some(Err(error)) => return Err(format!("read stdin: {error}")),
                None => return Ok(()),
            };
            let requested_name = UnitName::parse(request_line.trim())?;

            let mut rows = Vec::with_capacity(BOARD_ROWS as usize);
            for _ in 0..BOARD_ROWS {
                let board_line = match lines.next() {
                    Some(Ok(line)) => line,
                    Some(Err(error)) => return Err(format!("read stdin: {error}")),
                    None => return Ok(()),
                };
                rows.push(split_whitespace(&board_line));
            }

            let state = GameState::from_rows(my_side, &rows)?;
            let requested_unit = state.my_unit(requested_name).ok_or_else(|| {
                format!("requested unit {requested_name:?} was not found on the board")
            })?;

            let action = self.on_action(&state, requested_unit);
            let command = action.to_command(requested_unit.name)?;
            writeln!(output, "{command}").map_err(|error| format!("write stdout: {error}"))?;
            output.flush().map_err(|error| format!("flush stdout: {error}"))?;
        }
    }
}

fn parse_init_request(init_request: &str) -> Result<Side, String> {
    let parts = split_whitespace(init_request);
    if parts.len() != 2 || parts[0] != "init" {
        return Err(format!("expected init request, got {init_request:?}"));
    }
    Side::parse(&parts[1])
}

fn validate_unit_selection(selected_units: &[UnitCode]) -> Result<(), String> {
    if selected_units.len() != 3 {
        return Err(format!(
            "choose_units() must return exactly 3 unit codes, got {}",
            selected_units.len()
        ));
    }
    for (index, unit_code) in selected_units.iter().enumerate() {
        if selected_units[..index].contains(unit_code) {
            return Err(format!(
                "choose_units() returned duplicate units: {selected_units:?}"
            ));
        }
    }
    Ok(())
}

fn split_whitespace(line: &str) -> Vec<String> {
    line.split_whitespace().map(str::to_string).collect()
}

// === === === === === === === === === === === === === === === === === === === === === === ===
// Embedded model weight helpers (std-only)
// === === === === === === === === === === === === === === === === === === === === === === ===

fn base64_value(byte: u8) -> Result<u8, String> {
    match byte {
        b'A'..=b'Z' => Ok(byte - b'A'),
        b'a'..=b'z' => Ok(byte - b'a' + 26),
        b'0'..=b'9' => Ok(byte - b'0' + 52),
        b'+' => Ok(62),
        b'/' => Ok(63),
        _ => Err(format!("invalid base64 character: {:?}", byte as char)),
    }
}

/// Decode standard base64 (with `=` padding) into raw bytes.
/// ASCII whitespace inside the string is ignored.
pub fn decode_base64(encoded: &str) -> Result<Vec<u8>, String> {
    let cleaned: Vec<u8> = encoded
        .bytes()
        .filter(|byte| !byte.is_ascii_whitespace())
        .collect();
    if cleaned.len() % 4 != 0 {
        return Err("base64 length must be a multiple of 4".to_string());
    }

    let mut output = Vec::with_capacity(cleaned.len() / 4 * 3);
    let chunk_count = cleaned.len() / 4;
    for (chunk_index, chunk) in cleaned.chunks(4).enumerate() {
        let is_last_chunk = chunk_index + 1 == chunk_count;
        let mut values = [0u8; 4];
        let mut padding = 0usize;

        for (index, &byte) in chunk.iter().enumerate() {
            if byte == b'=' {
                if !is_last_chunk || index < 2 {
                    return Err("invalid base64 padding".to_string());
                }
                padding += 1;
                values[index] = 0;
                continue;
            }
            if padding > 0 {
                return Err("invalid base64 padding".to_string());
            }
            values[index] = base64_value(byte)?;
        }

        output.push((values[0] << 2) | (values[1] >> 4));
        if padding < 2 {
            output.push(((values[1] & 0x0f) << 4) | (values[2] >> 2));
        }
        if padding < 1 {
            output.push(((values[2] & 0x03) << 6) | values[3]);
        }
    }

    Ok(output)
}

/// Decode a base64 string into little-endian `f32` weights.
pub fn decode_weights_f32(encoded: &str) -> Result<Vec<f32>, String> {
    let bytes = decode_base64(encoded)?;
    if bytes.len() % 4 != 0 {
        return Err(format!(
            "f32 weight payload length must be a multiple of 4, got {}",
            bytes.len()
        ));
    }
    Ok(bytes
        .chunks_exact(4)
        .map(|chunk| f32::from_le_bytes([chunk[0], chunk[1], chunk[2], chunk[3]]))
        .collect())
}

/// Decode a base64 string into little-endian `f64` weights.
pub fn decode_weights_f64(encoded: &str) -> Result<Vec<f64>, String> {
    let bytes = decode_base64(encoded)?;
    if bytes.len() % 8 != 0 {
        return Err(format!(
            "f64 weight payload length must be a multiple of 8, got {}",
            bytes.len()
        ));
    }
    Ok(bytes
        .chunks_exact(8)
        .map(|chunk| {
            f64::from_le_bytes([
                chunk[0], chunk[1], chunk[2], chunk[3], chunk[4], chunk[5], chunk[6], chunk[7],
            ])
        })
        .collect())
}
