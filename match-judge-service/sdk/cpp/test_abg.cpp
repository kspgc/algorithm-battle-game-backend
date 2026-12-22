#include "abg.hpp"

#include <cassert>
#include <functional>
#include <iostream>
#include <sstream>
#include <string>
#include <vector>

using namespace abg;

std::vector<std::vector<std::string>> makeRows(
    const std::vector<std::pair<Position, std::string>>& overrides = {}) {
    std::vector<std::vector<std::string>> rows(
        kBoardRows, std::vector<std::string>(kBoardCols, "#"));
    for (const auto& entry : overrides) {
        rows[static_cast<std::size_t>(entry.first.y)]
            [static_cast<std::size_t>(entry.first.x)] = entry.second;
    }
    return rows;
}

void assertThrowsInvalidArgument(const std::function<void()>& action) {
    bool threw = false;
    try {
        action();
    } catch (const std::invalid_argument&) {
        threw = true;
    }
    assert(threw);
}

void testDirectionsAndPositions() {
    assert(deltaX(Direction::Left) == -1);
    assert(deltaX(Direction::Right) == 1);
    assert(deltaY(Direction::Up) == -1);
    assert(deltaY(Direction::Down) == 1);
    assert(opposite(Direction::Up) == Direction::Down);
    assert(opposite(Direction::Left) == Direction::Right);
    assert(parseDirection(" Right ") == Direction::Right);

    const Position origin{3, 3};
    assert(origin.moved(Direction::Up) == (Position{3, 2}));
    assert((Position{0, 2}).isValid());
    assert(!(Position{0, 1}).isValid());
    assert(!(Position{12, 5}).isValid());
    assert((Position{6, 0}).isValid());
}

void testActionCommands() {
    assert(Action::move(Direction::Right).toCommand(UnitName::Th) == "move right");
    assert(Action::attack(Direction::Up).toCommand(UnitName::La) == "attack up");
    assert(Action::push(Direction::Left).toCommand(UnitName::Ta) == "push left");
    assert(Action::pull(Direction::Down).toCommand(UnitName::Pu) == "pull down");
    assert(
        Action::explosion(Position{12, 3}).toCommand(UnitName::Ma) ==
        "explosion 12 3");
    for (const UnitName unitName : {
             UnitName::Th,
             UnitName::Tw0,
             UnitName::Tw1,
             UnitName::La,
             UnitName::Pu,
             UnitName::Ta,
             UnitName::Ma,
         }) {
        assert(Action::pass().toCommand(unitName) == "pass");
    }

    assertThrowsInvalidArgument([&]() {
        Action::attack(Direction::Up).toCommand(UnitName::Th);
    });
    assertThrowsInvalidArgument([&]() {
        Action::explosion(Position{1, 1}).toCommand(UnitName::La);
    });
    assertThrowsInvalidArgument([&]() {
        Action::pull(Direction::Up).toCommand(UnitName::Ta);
    });
}

void testGameStateParsing() {
    const auto rows = makeRows({
        {{0, 2}, "th_b_3"},
        {{12, 3}, "la_r_2|e_b_2|e_r_1"},
        {{6, 6}, "#|e_b_2"},
    });
    const GameState state(Side::Blue, rows);

    assert(state.units().size() == 2);
    assert(state.myUnits().size() == 1);
    assert(state.enemyUnits().size() == 1);

    const Unit* myTh = state.myUnit(UnitName::Th);
    assert(myTh != nullptr);
    assert(myTh->side == Side::Blue);
    assert(myTh->hp == 3);
    assert(myTh->position == (Position{0, 2}));
    assert(myTh->isMine);
    assert(!myTh->isEnemy());

    const std::vector<ExplosionMarker> markers =
        state.explosionMarkersAt(Position{12, 3});
    assert(markers.size() == 2);
    assert(markers[0] == (ExplosionMarker{Side::Blue, 2}));
    assert(markers[1] == (ExplosionMarker{Side::Red, 1}));
    assert(state.explosionMarkersAt(Position{1, 1}).empty());

    const auto redState = GameState(
        Side::Red,
        makeRows({
            {{12, 2}, "th_b_3"},
            {{0, 2}, "th_r_3"},
        }));
    assert(redState.unitAt(Position{0, 2})->isMine);
    assert(redState.unitAt(Position{12, 2})->isEnemy());
}

void testGameStateRejectsMalformedInput() {
    auto rows = makeRows();
    rows.pop_back();
    assertThrowsInvalidArgument([&]() {
        GameState(Side::Blue, rows);
    });
    assertThrowsInvalidArgument([&]() {
        GameState(parseSide("x"), makeRows());
    });
}

class TestBot : public Bot {
public:
    std::vector<UnitCode> chooseUnits() override {
        return {UnitCode::Th, UnitCode::Tw, UnitCode::La};
    }

    Action onAction(const GameState& state, const Unit& unit) override {
        std::cout << "debug from callback\n";
        assert(state.mySide() == Side::Blue);
        assert(unit.name == UnitName::Th);
        assert(unit.isMine);
        return Action::move(Direction::Right);
    }
};

void testBotRun() {
    const auto rows = makeRows({{{0, 2}, "th_b_3"}});
    std::ostringstream inputBuilder;
    inputBuilder << "init b\n";
    inputBuilder << "th\n";
    for (const auto& row : rows) {
        for (std::size_t index = 0; index < row.size(); index += 1) {
            if (index > 0) {
                inputBuilder << ' ';
            }
            inputBuilder << row[index];
        }
        inputBuilder << '\n';
    }

    std::istringstream input(inputBuilder.str());
    std::ostringstream output;
    std::ostringstream errorOutput;
    TestBot bot;
    assert(bot.run(input, output, errorOutput) == 0);

    assert(output.str() == "th tw la\nmove right\n");
    assert(errorOutput.str() == "debug from callback\n");
}

int main() {
    testDirectionsAndPositions();
    testActionCommands();
    testGameStateParsing();
    testGameStateRejectsMalformedInput();
    testBotRun();
    std::cout << "all C++ SDK tests passed\n";
    return 0;
}
