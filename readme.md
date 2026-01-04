# logtool 使用指南

## 简介
logtool 是一个强大的日志分析工具，支持实时过滤、链路追踪和统计分析。

## 功能特性

### 1. 基础过滤
- **按级别过滤**: `-level`
- **按模块过滤**: `-module`
- **按操作过滤**: `-action`
- **按 TraceID 过滤**: `-trace-id`

### 2. 高级过滤
- **正则表达式**: `-regex` - 支持模式匹配
- **耗时过滤**: `-duration` - 支持 `>`, `<`, `=` 比较
- **慢查询高亮**: `-slow` - 标记超过阈值的慢查询

### 3. 链路追踪模式 (`-mode trace`)
- 按 TraceID 聚合所有相关日志
- 显示完整请求链路
- 计算总耗时

### 4. 统计分析模式 (`-mode stats`)
- 实时显示 QPS
- 错误率统计
- 慢查询统计
- Top 模块/操作排行

## 使用示例

### 基础用法

```bash
# 分析指定文件
./logtool app.log

# 过滤错误日志
./logtool -level error app.log

# 过滤特定模块
./logtool -module gorm app.log

# 过滤特定操作
./logtool -action "INSERT" app.log

# 按 TraceID 过滤
./logtool -trace-id "8cd4bbf9-53e3-4047-a791-61fd700d9a7c" app.log
```

### 管道使用（实时监控）

```bash
# 实时过滤 SET 操作（你提到的场景）
tail -f app.log | ./logtool -action SET

# 实时监控 Redis 操作
tail -f app.log | ./logtool -module redis

# 实时监控错误日志
tail -f app.log | ./logtool -level error
```

### 高级过滤

```bash
# 正则表达式过滤
./logtool -regex "INSERT INTO.*operate_log" app.log

# 耗时大于 0.1 秒的查询
./logtool -duration ">0.1" app.log

# 耗时小于 0.01 秒的查询
./logtool -duration "<0.01" app.log

# 组合过滤
tail -f app.log | ./logtool -module gorm -duration ">0.1"
```

### 慢查询标记

```bash
# 标记超过 0.1 秒的慢查询（标黄显示）
./logtool -slow 0.1 app.log

# 标记超过 1 秒的慢查询
tail -f app.log | ./logtool -slow 1.0

# 组合使用：过滤 INSERT 并标记慢查询
./logtool -action "INSERT" -slow 0.05 app.log
```

### 链路追踪模式

```bash
# 按指定 TraceID 追踪完整请求链路
./logtool -mode trace -trace-id "8cd4bbf9-53e3-4047-a791-61fd700d9a7c" app.log

# 链路追踪 + 模块过滤
./logtool -mode trace -trace-id "xxx" -module gorm app.log

# 示例输出：
# ==================================================
# [TRACE] 链路追踪报告
# TraceID: 8cd4bbf9-53e3-4047-a791-61fd700d9a7c
# 日志条目数: 4
# ==================================================
#
# [1] 2025-12-26 16:03:44 | log.info | pkg/gorm
#   操作: SELECT ...
#   耗时: 0.022338s
#
# [2] 2025-12-26 16:03:44 | log.info | pkg/gorm
#   操作: INSERT ...
#   耗时: 0.019999s
#
# ...
```

### 统计分析模式

```bash
# 实时统计（适用于 tail -f）
tail -f app.log | ./logtool -mode stats

# 统计特定模块
tail -f app.log | ./logtool -mode stats -module gorm

# 统计慢查询
tail -f app.log | ./logtool -mode stats -duration ">0.1"

# 示例输出：
# =========================================
# [STATS] 实时统计 (运行 2.0s)
# 总日志数: 238 | QPS: 50.0 | 错误率: 1.26%
# 慢查询: 19 | 平均耗时: 14.75s
# ----------------------------------------
# Top 模块:
#   pkg/gorm: 52
#   data/gorm-opc: 27
#   pkg/redis: 27
# ----------------------------------------
# Top 操作:
#   doWithTimeout.SET: 9
#   doWithTimeout.GET: 9
#   SELECT ...: 8
# =========================================
```

## 日志格式

logtool 支持的 JSON 日志格式示例：

```json
{
  "x_level": "log.info",
  "x_module": "pkg/gorm",
  "x_date": "2025-12-26 16:43:47",
  "x_action": "INSERT INTO ...",
  "x_duration": 0.023263166,
  "x_error": "",
  "x_msg": "",
  "x_param": "{}",
  "x_trace_id": "8cd4bbf9-53e3-4047-a791-61fd700d9a7c",
  "x_server_ip": "localhost"
}
```

## 颜色说明

- **绿色**: log.info 级别
- **红色**: log.error 级别、错误信息
- **黄色**: 慢查询、TraceID
- **蓝色**: 模块名
- **青色**: 时间、标题

## 常见场景

### 场景 1：调试慢查询
```bash
# 查看所有超过 0.1 秒的数据库操作
tail -f app.log | ./logtool -module gorm -duration ">0.1"

# 查看超过 1 秒的请求
tail -f app.log | ./logtool -duration ">1" -slow 1
```

### 场景 2：追踪特定请求
```bash
# 1. 找到 TraceID
./logtool app.log | grep "API请求"

# 2. 追踪完整链路
./logtool -mode trace -trace-id "xxx" app.log
```

### 场景 3：监控系统健康
```bash
# 实时查看错误和慢查询
tail -f app.log | ./logtool -mode stats -slow 0.1
```

### 场景 4：分析特定功能
```bash
# 分析 Redis 操作
tail -f app.log | ./logtool -module redis

# 分析特定的 API 接口
tail -f app.log | ./logtool -regex "POST /api/user"
```

## 性能建议

1. **使用管道**: 对于大文件，优先使用 `cat` 或 `tail -f` 配合管道
2. **组合过滤**: 尽早应用过滤条件减少处理量
3. **统计模式**: 对于生产环境监控，使用 `stats` 模式获取概览

## 获取帮助

```bash
./logtool --help
```

## 构建

```bash
cd logtool
go build -o logtool
```

## 添加至环境变量
```bash
mkdir -p ~/bin

cp ./logtool ~/bin/

chmod +x ~/bin/logtool
# 检查是否已经添加，没有添加自动添加
grep -q 'export PATH=\"$HOME/bin:$PATH\"' ~/.zshrc && echo \"\" || echo 'export PATH=\"$HOME/bin:$PATH\"' >> ~/.zshrc && echo \"\"

source ~/.zshrc && which logtool

# 确保添加ceng gong
export PATH=\"$HOME/bin:$PATH\" && logtool --help

source ~/.zshrc
```