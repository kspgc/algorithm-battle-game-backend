# `engine` 通用回合制遊戲引擎抽象層


## 前言
`internal/engine` 是 `match-judge-service` 的抽象層之一，提供跨遊戲通用的角色模型、行為指令等。
本 package 不包含任何遊戲實現。


## 目錄與依賴方向
```text
internal/
├── judge/                  # 裁判核心 (定義 judge.GameEngine 介面)
└── engine/                 # 通用抽象層 (純介面、DTO 與基礎補全)
    ├── README.md           # 本說明文件
    ├── action.go           # 座標、動作指令 (CharacterAction)、對局紀錄 (BattleRecord)
    ├── character.go        # 角色介面 (Character)、工廠與基礎補全 (BaseCharacter)
    ├── context.go          # 戰鬥環境上下文介面 (BattleContext)
    ├── rule.go             # 遊戲規則抽象 (GameRule) 與結算結構 (MatchOutcome)
    └── games/              # 具體遊戲實作區 (各遊戲彼此完全隔離)
        └── <game_name>/    # 實作 judge.GameEngine 並組合 engine 元件
```

**依賴原則**：`judge` <- `engine/games/<game_name>` -> `engine` (禁止 `engine` 反向依賴任何具體遊戲套件)。


## 新增一款遊戲的標準開發流程
1. **建立遊戲目錄**：在 `internal/engine/games/` 下建立新套件 (例如 `internal/engine/games/tactics/`)。
2. **實作 `BattleContext`**：根據該遊戲的地圖結構 (如削角棋盤、無網格卡牌場地) 實作 `engine.BattleContext`。
3. **實作具體角色**：建立角色結構並嵌入 `*engine.BaseCharacter`，僅需覆寫有特殊行為的方法 (如 `ExecuteAction`、`TakeDamage`、`ToPublicState`)。
   - `NewBaseCharacter(id, charType, owner, position, maxHP, speed)` 參數依序為：**角色唯一識別碼、職業類型字串、所屬陣營、初始座標、最大血量 (初始 HP 自動設為滿血)、速度值**。
   ```go
   type Warrior struct {
       *engine.BaseCharacter
   }

   func NewWarrior(id string, owner judge.PlayerSide, position engine.Position) *Warrior {
       return &Warrior{
           // 參數依序: id, charType, owner, position, maxHP, speed
           BaseCharacter: engine.NewBaseCharacter(id, "WARRIOR", owner, position, 5, 10),
       }
   }

   func (warrior *Warrior) ExecuteAction(action engine.CharacterAction, ctx engine.BattleContext) error {
       // 實作移動與攻擊邏輯
       return nil
   }
   ```
4. **對接裁判服務 (`judge.GameEngine`)**：在該遊戲套件內實作 `InitializeMatch` 與 `ExecuteTurn`，於此層處理**雙方視角正規化 (如 180 度座標翻轉)**、**超時懲罰規則**以及 **計分結算**。
