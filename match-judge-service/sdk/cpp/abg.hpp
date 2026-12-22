#pragma once

#include <algorithm>
#include <cctype>
#include <iostream>
#include <optional>
#include <sstream>
#include <stdexcept>
#include <string>
#include <string_view>
#include <utility>
#include <vector>

namespace abg {

constexpr int kBoardCols = 13;
constexpr int kBoardRows = 7;

enum class Side {
    Blue,
    Red,
};

enum class UnitCode {
    Th,
    Tw,
    La,
    Pu,
    Ta,
    Ma,
};

enum class UnitName {
    Th,
    Tw0,
    Tw1,
    La,
    Pu,
    Ta,
    Ma,
};

enum class Direction {
    Up,
    Down,
    Left,
    Right,
};

enum class ActionKind {
    Move,
    Attack,
    Push,
    Pull,
    Explosion,
    Pass,
};

inline std::string trim(std::string_view text) {
    std::size_t start = 0;
    while (start < text.size() && std::isspace(static_cast<unsigned char>(text[start])) != 0) {
        start += 1;
    }
    std::size_t end = text.size();
    while (end > start && std::isspace(static_cast<unsigned char>(text[end - 1])) != 0) {
        end -= 1;
    }
    return std::string(text.substr(start, end - start));
}

inline std::string lowercase(std::string_view text) {
    std::string result(text);
    std::transform(result.begin(), result.end(), result.begin(), [](unsigned char character) {
        return static_cast<char>(std::tolower(character));
    });
    return result;
}

inline std::vector<std::string> splitCharacter(std::string_view text, char delimiter) {
    std::vector<std::string> parts;
    std::size_t start = 0;
    while (true) {
        const std::size_t position = text.find(delimiter, start);
        if (position == std::string_view::npos) {
            parts.emplace_back(text.substr(start));
            return parts;
        }
        parts.emplace_back(text.substr(start, position - start));
        start = position + 1;
    }
}

inline std::vector<std::string> splitWhitespace(std::string_view text) {
    std::vector<std::string> parts;
    std::size_t index = 0;
    while (index < text.size()) {
        while (index < text.size() &&
               std::isspace(static_cast<unsigned char>(text[index])) != 0) {
            index += 1;
        }
        if (index >= text.size()) {
            break;
        }
        const std::size_t start = index;
        while (index < text.size() &&
               std::isspace(static_cast<unsigned char>(text[index])) == 0) {
            index += 1;
        }
        parts.emplace_back(text.substr(start, index - start));
    }
    return parts;
}

inline int parseStrictInt(std::string_view text) {
    if (text.empty()) {
        throw std::invalid_argument("invalid integer: empty");
    }
    int value = 0;
    std::size_t consumed = 0;
    try {
        value = std::stoi(std::string(text), &consumed);
    } catch (const std::exception&) {
        throw std::invalid_argument("invalid integer: " + std::string(text));
    }
    if (consumed != text.size()) {
        throw std::invalid_argument("invalid integer: " + std::string(text));
    }
    return value;
}

inline std::string toString(Side side) {
    return side == Side::Blue ? "b" : "r";
}

inline Side parseSide(std::string_view text) {
    const std::string normalized = lowercase(trim(text));
    if (normalized == "b") {
        return Side::Blue;
    }
    if (normalized == "r") {
        return Side::Red;
    }
    throw std::invalid_argument("invalid side: " + std::string(text));
}

inline std::string toString(UnitCode unitCode) {
    switch (unitCode) {
        case UnitCode::Th:
            return "th";
        case UnitCode::Tw:
            return "tw";
        case UnitCode::La:
            return "la";
        case UnitCode::Pu:
            return "pu";
        case UnitCode::Ta:
            return "ta";
        case UnitCode::Ma:
            return "ma";
    }
    throw std::invalid_argument("invalid unit code");
}

inline UnitCode parseUnitCode(std::string_view text) {
    const std::string normalized = lowercase(trim(text));
    if (normalized == "th") {
        return UnitCode::Th;
    }
    if (normalized == "tw") {
        return UnitCode::Tw;
    }
    if (normalized == "la") {
        return UnitCode::La;
    }
    if (normalized == "pu") {
        return UnitCode::Pu;
    }
    if (normalized == "ta") {
        return UnitCode::Ta;
    }
    if (normalized == "ma") {
        return UnitCode::Ma;
    }
    throw std::invalid_argument("invalid unit code: " + std::string(text));
}

inline std::string toString(UnitName unitName) {
    switch (unitName) {
        case UnitName::Th:
            return "th";
        case UnitName::Tw0:
            return "tw0";
        case UnitName::Tw1:
            return "tw1";
        case UnitName::La:
            return "la";
        case UnitName::Pu:
            return "pu";
        case UnitName::Ta:
            return "ta";
        case UnitName::Ma:
            return "ma";
    }
    throw std::invalid_argument("invalid unit name");
}

inline UnitName parseUnitName(std::string_view text) {
    const std::string normalized = lowercase(trim(text));
    if (normalized == "th") {
        return UnitName::Th;
    }
    if (normalized == "tw0") {
        return UnitName::Tw0;
    }
    if (normalized == "tw1") {
        return UnitName::Tw1;
    }
    if (normalized == "la") {
        return UnitName::La;
    }
    if (normalized == "pu") {
        return UnitName::Pu;
    }
    if (normalized == "ta") {
        return UnitName::Ta;
    }
    if (normalized == "ma") {
        return UnitName::Ma;
    }
    throw std::invalid_argument("invalid unit name: " + std::string(text));
}

inline int deltaX(Direction direction) {
    if (direction == Direction::Left) {
        return -1;
    }
    if (direction == Direction::Right) {
        return 1;
    }
    return 0;
}

inline int deltaY(Direction direction) {
    if (direction == Direction::Up) {
        return -1;
    }
    if (direction == Direction::Down) {
        return 1;
    }
    return 0;
}

inline Direction opposite(Direction direction) {
    switch (direction) {
        case Direction::Up:
            return Direction::Down;
        case Direction::Down:
            return Direction::Up;
        case Direction::Left:
            return Direction::Right;
        case Direction::Right:
            return Direction::Left;
    }
    return direction;
}

inline Direction parseDirection(std::string_view text) {
    const std::string normalized = lowercase(trim(text));
    if (normalized == "up") {
        return Direction::Up;
    }
    if (normalized == "down") {
        return Direction::Down;
    }
    if (normalized == "left") {
        return Direction::Left;
    }
    if (normalized == "right") {
        return Direction::Right;
    }
    throw std::invalid_argument("invalid direction: " + std::string(text));
}

inline std::string toString(Direction direction) {
    switch (direction) {
        case Direction::Up:
            return "up";
        case Direction::Down:
            return "down";
        case Direction::Left:
            return "left";
        case Direction::Right:
            return "right";
    }
    throw std::invalid_argument("invalid direction");
}

struct Position {
    int x;
    int y;

    bool isValid() const {
        if (x < 0 || x >= kBoardCols) {
            return false;
        }
        if (y < 0 || y >= kBoardRows) {
            return false;
        }
        if (x == 0 || x == kBoardCols - 1) {
            return y >= 2 && y <= 4;
        }
        return true;
    }

    Position moved(Direction direction) const {
        return Position{x + deltaX(direction), y + deltaY(direction)};
    }

    bool operator==(const Position& other) const = default;
};

inline bool isValidPosition(Position position) {
    return position.isValid();
}

class Action {
public:
    static Action move(Direction direction) {
        return Action(ActionKind::Move, direction, std::nullopt);
    }

    static Action attack(Direction direction) {
        return Action(ActionKind::Attack, direction, std::nullopt);
    }

    static Action push(Direction direction) {
        return Action(ActionKind::Push, direction, std::nullopt);
    }

    static Action pull(Direction direction) {
        return Action(ActionKind::Pull, direction, std::nullopt);
    }

    static Action explosion(Position position) {
        return Action(ActionKind::Explosion, std::nullopt, position);
    }

    static Action pass() {
        return Action(ActionKind::Pass, std::nullopt, std::nullopt);
    }

    ActionKind kind() const {
        return kind_;
    }

    std::optional<Direction> direction() const {
        return direction_;
    }

    std::optional<Position> position() const {
        return position_;
    }

    std::string toCommand(UnitName unitName) const {
        if (!isActionAllowed(unitName, kind_)) {
            throw std::invalid_argument(
                "unit \"" + toString(unitName) + "\" cannot perform action \"" +
                actionKindName(kind_) + "\"");
        }
        if (kind_ == ActionKind::Pass) {
            return "pass";
        }
        if (kind_ == ActionKind::Explosion) {
            if (!position_.has_value()) {
                throw std::invalid_argument("explosion requires a position");
            }
            return "explosion " + std::to_string(position_->x) + " " +
                   std::to_string(position_->y);
        }
        if (!direction_.has_value()) {
            throw std::invalid_argument(actionKindName(kind_) + " requires a direction");
        }
        return actionKindName(kind_) + " " + toString(*direction_);
    }

private:
    Action(
        ActionKind kind,
        std::optional<Direction> direction,
        std::optional<Position> position)
        : kind_(kind), direction_(direction), position_(position) {
        if (kind_ == ActionKind::Pass) {
            if (direction_.has_value()) {
                throw std::invalid_argument("pass does not take a direction");
            }
            if (position_.has_value()) {
                throw std::invalid_argument("pass does not take a position");
            }
        } else if (kind_ == ActionKind::Explosion) {
            if (direction_.has_value()) {
                throw std::invalid_argument("explosion does not take a direction");
            }
            if (!position_.has_value()) {
                throw std::invalid_argument("explosion requires a position");
            }
        } else {
            if (position_.has_value()) {
                throw std::invalid_argument(actionKindName(kind_) + " does not take a position");
            }
            if (!direction_.has_value()) {
                throw std::invalid_argument(actionKindName(kind_) + " requires a direction");
            }
        }
    }

    static std::string actionKindName(ActionKind kind) {
        switch (kind) {
            case ActionKind::Move:
                return "move";
            case ActionKind::Attack:
                return "attack";
            case ActionKind::Push:
                return "push";
            case ActionKind::Pull:
                return "pull";
            case ActionKind::Explosion:
                return "explosion";
            case ActionKind::Pass:
                return "pass";
        }
        throw std::invalid_argument("invalid action kind");
    }

    static bool isActionAllowed(UnitName unitName, ActionKind kind) {
        if (kind == ActionKind::Pass) {
            return true;
        }
        if (unitName == UnitName::Th) {
            return kind == ActionKind::Move;
        }
        if (unitName == UnitName::Pu) {
            return kind == ActionKind::Move || kind == ActionKind::Attack ||
                   kind == ActionKind::Pull;
        }
        if (unitName == UnitName::Ta) {
            return kind == ActionKind::Move || kind == ActionKind::Attack ||
                   kind == ActionKind::Push;
        }
        if (unitName == UnitName::Ma) {
            return kind == ActionKind::Move || kind == ActionKind::Attack ||
                   kind == ActionKind::Explosion;
        }
        return kind == ActionKind::Move || kind == ActionKind::Attack;
    }

    ActionKind kind_;
    std::optional<Direction> direction_;
    std::optional<Position> position_;
};

struct ExplosionMarker {
    Side side;
    int remainingTurns;

    bool operator==(const ExplosionMarker& other) const = default;
};

struct Unit {
    UnitName name;
    Side side;
    int hp;
    Position position;
    bool isMine;

    int x() const {
        return position.x;
    }

    int y() const {
        return position.y;
    }

    bool isEnemy() const {
        return !isMine;
    }
};

class GameState {
public:
    GameState(Side mySide, const std::vector<std::vector<std::string>>& rows)
        : mySide_(mySide) {
        if (rows.size() != static_cast<std::size_t>(kBoardRows)) {
            throw std::invalid_argument(
                "expected " + std::to_string(kBoardRows) + " board rows, got " +
                std::to_string(rows.size()));
        }
        for (int y = 0; y < kBoardRows; y += 1) {
            const std::vector<std::string>& row = rows[static_cast<std::size_t>(y)];
            if (row.size() != static_cast<std::size_t>(kBoardCols)) {
                throw std::invalid_argument(
                    "expected " + std::to_string(kBoardCols) + " cells in row " +
                    std::to_string(y) + ", got " + std::to_string(row.size()));
            }
            for (int x = 0; x < kBoardCols; x += 1) {
                parseCell(Position{x, y}, row[static_cast<std::size_t>(x)]);
            }
        }
    }

    Side mySide() const {
        return mySide_;
    }

    int width() const {
        return kBoardCols;
    }

    int height() const {
        return kBoardRows;
    }

    const std::vector<Unit>& units() const {
        return units_;
    }

    std::vector<Unit> myUnits() const {
        std::vector<Unit> result;
        for (const Unit& unit : units_) {
            if (unit.isMine) {
                result.push_back(unit);
            }
        }
        return result;
    }

    std::vector<Unit> enemyUnits() const {
        std::vector<Unit> result;
        for (const Unit& unit : units_) {
            if (unit.isEnemy()) {
                result.push_back(unit);
            }
        }
        return result;
    }

    const Unit* unitAt(Position position) const {
        for (const Unit& unit : units_) {
            if (unit.position == position) {
                return &unit;
            }
        }
        return nullptr;
    }

    const Unit* myUnit(UnitName name) const {
        for (const Unit& unit : units_) {
            if (unit.isMine && unit.name == name) {
                return &unit;
            }
        }
        return nullptr;
    }

    const Unit* enemyUnit(UnitName name) const {
        for (const Unit& unit : units_) {
            if (unit.isEnemy() && unit.name == name) {
                return &unit;
            }
        }
        return nullptr;
    }

    std::vector<ExplosionMarker> explosionMarkersAt(Position position) const {
        for (const MarkerEntry& entry : markers_) {
            if (entry.position == position) {
                return entry.markers;
            }
        }
        return {};
    }

private:
    struct MarkerEntry {
        Position position;
        std::vector<ExplosionMarker> markers;
    };

    void parseCell(Position position, const std::string& cellText) {
        const std::vector<std::string> segments = splitCharacter(cellText, '|');
        const std::string& base = segments[0];

        if (base != "#") {
            const std::vector<std::string> parts = splitCharacter(base, '_');
            if (parts.size() != 3) {
                throw std::invalid_argument(
                    "invalid cell text at " + positionText(position) + ": \"" +
                    cellText + "\"");
            }
            const UnitName unitName = parseUnitName(parts[0]);
            const Side side = parseSide(parts[1]);
            const int hp = parseStrictInt(parts[2]);
            units_.push_back(Unit{
                unitName,
                side,
                hp,
                position,
                side == mySide_,
            });
        }

        std::vector<ExplosionMarker> markers;
        for (std::size_t index = 1; index < segments.size(); index += 1) {
            const std::vector<std::string> markerParts =
                splitCharacter(segments[index], '_');
            if (markerParts.size() != 3 || markerParts[0] != "e") {
                throw std::invalid_argument(
                    "invalid spell marker at " + positionText(position) + ": \"" +
                    cellText + "\"");
            }
            const Side markerSide = parseSide(markerParts[1]);
            const int remainingTurns = parseStrictInt(markerParts[2]);
            markers.push_back(ExplosionMarker{markerSide, remainingTurns});
        }
        if (!markers.empty()) {
            markers_.push_back(MarkerEntry{position, markers});
        }
    }

    static std::string positionText(Position position) {
        return "(" + std::to_string(position.x) + ", " +
               std::to_string(position.y) + ")";
    }

    Side mySide_;
    std::vector<Unit> units_;
    std::vector<MarkerEntry> markers_;
};

class Bot {
public:
    virtual ~Bot() = default;

    virtual std::vector<UnitCode> chooseUnits() = 0;

    virtual Action onAction(const GameState& state, const Unit& unit) = 0;

    void log(const std::string& message) const {
        *errorOutput_ << message << '\n';
    }

    int run(
        std::istream& input = std::cin,
        std::ostream& output = std::cout,
        std::ostream& errorOutput = std::cerr) {
        errorOutput_ = &errorOutput;

        std::string initLine;
        if (!std::getline(input, initLine)) {
            return 0;
        }
        const Side mySide = parseInitRequest(trim(initLine));

        std::vector<UnitCode> selectedUnits =
            invokeWithStdoutRedirected(errorOutput, [this]() {
                return chooseUnits();
            });
        validateUnitSelection(selectedUnits);

        for (std::size_t index = 0; index < selectedUnits.size(); index += 1) {
            if (index > 0) {
                output << ' ';
            }
            output << toString(selectedUnits[index]);
        }
        output << '\n';
        output.flush();

        while (true) {
            std::string requestLine;
            if (!std::getline(input, requestLine)) {
                return 0;
            }
            const UnitName requestedName = parseRequestedUnit(trim(requestLine));

            std::vector<std::vector<std::string>> rows;
            rows.reserve(kBoardRows);
            for (int rowIndex = 0; rowIndex < kBoardRows; rowIndex += 1) {
                std::string boardLine;
                if (!std::getline(input, boardLine)) {
                    return 0;
                }
                rows.push_back(splitWhitespace(boardLine));
            }

            const GameState state(mySide, rows);
            const Unit* requestedUnit = state.myUnit(requestedName);
            if (requestedUnit == nullptr) {
                throw std::runtime_error(
                    "requested unit \"" + toString(requestedName) +
                    "\" was not found on the board");
            }

            const Action action =
                invokeWithStdoutRedirected(errorOutput, [this, &state, requestedUnit]() {
                    return onAction(state, *requestedUnit);
                });
            output << action.toCommand(requestedUnit->name) << '\n';
            output.flush();
        }
    }

private:
    template <typename Callback>
    static auto invokeWithStdoutRedirected(
        std::ostream& errorOutput,
        Callback callback) -> decltype(callback()) {
        struct RedirectGuard {
            std::streambuf* previous;
            explicit RedirectGuard(std::ostream& errorStream)
                : previous(std::cout.rdbuf(errorStream.rdbuf())) {}
            ~RedirectGuard() {
                std::cout.rdbuf(previous);
            }
        };
        RedirectGuard guard(errorOutput);
        return callback();
    }

    static Side parseInitRequest(const std::string& initRequest) {
        const std::vector<std::string> parts = splitWhitespace(initRequest);
        if (parts.size() != 2 || parts[0] != "init") {
            throw std::runtime_error(
                "expected init request, got \"" + initRequest + "\"");
        }
        return parseSide(parts[1]);
    }

    static UnitName parseRequestedUnit(const std::string& requestedUnit) {
        return parseUnitName(requestedUnit);
    }

    static void validateUnitSelection(const std::vector<UnitCode>& selectedUnits) {
        if (selectedUnits.size() != 3) {
            throw std::invalid_argument(
                "chooseUnits() must return exactly 3 unit codes, got " +
                std::to_string(selectedUnits.size()));
        }
        for (std::size_t index = 0; index < selectedUnits.size(); index += 1) {
            for (std::size_t otherIndex = index + 1;
                 otherIndex < selectedUnits.size();
                 otherIndex += 1) {
                if (selectedUnits[index] == selectedUnits[otherIndex]) {
                    throw std::invalid_argument(
                        "chooseUnits() returned duplicate units");
                }
            }
        }
    }

    std::ostream* errorOutput_ = &std::cerr;
};

}  // namespace abg
