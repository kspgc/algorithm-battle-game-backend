# worker Redis 用法

`internal/worker` 提供 Redis 連線、任務格式檢查、結果訊息格式，給 worker 直接呼叫。

## 1. 建立連線

```go
address := worker.RedisAddressFromEnvironment() // 讀 REDIS_ADDR，沒設就是 localhost:6379
queue, err := worker.NewRedisQueue(ctx, address)
if err != nil {
    return err
}
defer queue.Close()
```

需要其他 Redis 操作可以直接用 `queue.Client()` 拿 `*redis.Client`。

## 2. 取任務

```go
rawTask, found, err := queue.PopTask(ctx, 5*time.Second)
if err != nil {
    // Redis 錯誤，log 後稍等再試
    return err
}
if !found {
    continue // 5 秒內沒有任務，正常
}
```

## 3. 檢查任務格式

```go
task, parseError := worker.ParseMatchTask(rawTask)
if parseError != nil {
    if parseError.Code == worker.MatchTaskErrorCodeDeadLetter {
        // JSON 壞掉或沒有 match_id → 原字串送 dead queue
        queue.PushDeadTask(ctx, rawTask)
    } else {
        // 有 match_id 但欄位不合法 → 回 failed
        result := worker.NewFailedMatchResult(
            parseError.MatchID,
            worker.MatchResultErrorCodeInvalidTask,
            parseError.Message,
        )
        payload, _ := worker.EncodeMatchResult(result)
        queue.PushResult(ctx, payload)
    }
    continue
}
```

`task` 是 `MatchTaskMessage`，裡面有：
`schema_version`、`match_id`、`game_type`、`seed`、`player_one_language`、`player_one_code`、`player_two_language`、`player_two_code`。

未知欄位會被忽略。語言只檢查非空，支援哪些語言由 worker 自己決定。

## 4. 發結果

```go
// 開始執行
running := worker.NewRunningMatchResult(task.MatchID)
payload, _ := worker.EncodeMatchResult(running)
queue.PushResult(ctx, payload) // 失敗只 log，不中斷

// 成功
finished := worker.NewFinishedMatchResult(task.MatchID, report)
payload, _ = worker.EncodeMatchResult(finished)
queue.PushResult(ctx, payload)

// 失敗
failed := worker.NewFailedMatchResult(
    task.MatchID,
    worker.MatchResultErrorCodeEngineError,
    err.Error(),
)
payload, _ = worker.EncodeMatchResult(failed)
queue.PushResult(ctx, payload)
```

錯誤碼常數都在 `result_message.go`，例如 `invalid_task`、`unsupported_language`、`sandbox_acquire_failed`、`bot_start_failed`、`engine_error`、`match_timeout`、`internal_error`。

## Redis Key

- 任務：`abg:queue:match:tasks`
- 結果：`abg:queue:match:results`
- 死信：`abg:queue:match:tasks:dead`

生產者 `LPUSH`、消費者 `BRPOP`，逾時 5 秒。
