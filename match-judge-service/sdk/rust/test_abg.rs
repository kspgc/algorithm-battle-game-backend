#[path = "abg.rs"]
mod abg;

use abg::*;

fn make_rows(overrides: &[(Position, &str)]) -> Vec<Vec<String>> {
    let mut rows = vec![vec!["#".to_string(); BOARD_COLS as usize]; BOARD_ROWS as usize];
    for (position, cell) in overrides {
        rows[position.y as usize][position.x as usize] = (*cell).to_string();
    }
    rows
}

#[test]
fn directions_and_positions() {
    assert_eq!(Direction::Left.delta_x(), -1);
    assert_eq!(Direction::Right.delta_x(), 1);
    assert_eq!(Direction::Up.delta_y(), -1);
    assert_eq!(Direction::Down.delta_y(), 1);
    assert_eq!(Direction::Up.opposite(), Direction::Down);
    assert_eq!(Direction::Left.opposite(), Direction::Right);
    assert_eq!(Direction::parse(" Right ").unwrap(), Direction::Right);

    let origin = Position::new(3, 3);
    assert_eq!(origin.moved(Direction::Up), Position::new(3, 2));
    assert!(Position::new(0, 2).is_valid());
    assert!(!Position::new(0, 1).is_valid());
    assert!(!Position::new(12, 5).is_valid());
    assert!(Position::new(6, 0).is_valid());
    assert_eq!(
        Position::new(3, 3).direction_to(Position::new(4, 3)),
        Some(Direction::Right)
    );
}

#[test]
fn action_commands() {
    assert_eq!(
        Action::move_(Direction::Right)
            .to_command(UnitName::Th)
            .unwrap(),
        "move right"
    );
    assert_eq!(
        Action::attack(Direction::Up)
            .to_command(UnitName::La)
            .unwrap(),
        "attack up"
    );
    assert_eq!(
        Action::push(Direction::Left)
            .to_command(UnitName::Ta)
            .unwrap(),
        "push left"
    );
    assert_eq!(
        Action::pull(Direction::Down)
            .to_command(UnitName::Pu)
            .unwrap(),
        "pull down"
    );
    assert_eq!(
        Action::explosion(Position::new(12, 3))
            .to_command(UnitName::Ma)
            .unwrap(),
        "explosion 12 3"
    );
    for unit_name in [
        UnitName::Th,
        UnitName::Tw0,
        UnitName::Tw1,
        UnitName::La,
        UnitName::Pu,
        UnitName::Ta,
        UnitName::Ma,
    ] {
        assert_eq!(Action::pass().to_command(unit_name).unwrap(), "pass");
    }

    assert!(Action::attack(Direction::Up).to_command(UnitName::Th).is_err());
    assert!(Action::explosion(Position::new(1, 1))
        .to_command(UnitName::La)
        .is_err());
    assert!(Action::pull(Direction::Up).to_command(UnitName::Ta).is_err());
}

#[test]
fn board_parsing_and_queries() {
    let rows = make_rows(&[
        (Position::new(0, 2), "th_b_3"),
        (Position::new(1, 2), "tw0_b_3|e_r_1|e_b_2"),
        (Position::new(12, 4), "ma_r_2"),
    ]);
    let state = GameState::from_rows(Side::Blue, &rows).unwrap();

    assert_eq!(state.units().len(), 3);
    assert_eq!(state.my_units().len(), 2);
    assert_eq!(state.enemy_units().len(), 1);
    assert_eq!(state.my_unit(UnitName::Th).unwrap().position, Position::new(0, 2));
    assert_eq!(
        state.enemy_unit(UnitName::Ma).unwrap().position,
        Position::new(12, 4)
    );

    let markers = state.explosion_markers_at(Position::new(1, 2));
    assert_eq!(markers.len(), 2);
    assert_eq!(markers[0].side, Side::Red);
    assert_eq!(markers[0].remaining_turns, 1);
    assert_eq!(markers[1].side, Side::Blue);
    assert_eq!(markers[1].remaining_turns, 2);

    let th = state.my_unit(UnitName::Th).unwrap();
    assert!(state.can_move(th, Direction::Right) == false);
    assert!(state.can_move(th, Direction::Down));
    assert_eq!(
        state
            .first_unit_in_direction(Position::new(0, 2), Direction::Right, 1, 2)
            .unwrap()
            .unwrap()
            .name,
        UnitName::Tw0
    );
}

#[test]
fn pathfinding_and_attack_targets() {
    let rows = make_rows(&[
        (Position::new(0, 2), "th_b_3"),
        (Position::new(1, 2), "tw0_b_3|e_r_1|e_b_2"),
        (Position::new(12, 4), "ma_r_2"),
    ]);
    let state = GameState::from_rows(Side::Blue, &rows).unwrap();
    let th = state.my_unit(UnitName::Th).unwrap();

    let path = state.shortest_path_to_goal(th.position).unwrap();
    assert_eq!(path.origin, Position::new(0, 2));
    assert_eq!(path.next_step(), Some(Position::new(0, 3)));
    assert_eq!(path.next_direction(), Some(Direction::Down));
    assert!(GOAL_POSITIONS.contains(&path.destination().unwrap()));
    assert!(path.length() > 0);

    let la_like = Unit {
        name: UnitName::La,
        side: Side::Blue,
        hp: 3,
        position: Position::new(10, 3),
        is_mine: true,
    };
    let targets = state.attack_targets(&la_like, Direction::Right);
    assert!(targets.is_empty());

    let ma_enemy = state.enemy_unit(UnitName::Ma).unwrap();
    assert_eq!(ma_enemy.hp, 2);
}

#[test]
fn base64_and_weight_helpers() {
    assert_eq!(decode_base64("aGVsbG8=").unwrap(), b"hello");
    assert_eq!(decode_base64("aGVs bG8=\n").unwrap(), b"hello");
    assert_eq!(decode_base64("").unwrap(), b"");
    assert!(decode_base64("aGVsbG8").is_err());
    assert!(decode_base64("!!!!").is_err());

    // little-endian f32: 1.0, -2.5
    let mut raw = Vec::new();
    raw.extend_from_slice(&1.0f32.to_le_bytes());
    raw.extend_from_slice(&(-2.5f32).to_le_bytes());
    // {1.0f32, -2.5f32} little-endian bytes base64-encoded
    let weights = decode_weights_f32("AACAPwAAIMA=").unwrap();
    assert_eq!(weights, vec![1.0f32, -2.5f32]);
    assert!(decode_weights_f32("aGVsbG8=").is_err());
}
