package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fatih/color"
)

// LogEntry 定义日志结构（只包含核心字段，可选字段用指针）
type LogEntry struct {
	XLevel    string                 `json:"x_level"`
	XModule   string                 `json:"x_module"`
	XDate     string                 `json:"x_date"`
	XAction   *string                `json:"x_action"` // 可选字段
	XDuration *float64               `json:"x_duration"`
	XError    string                 `json:"x_error"`
	XMsg      string                 `json:"x_msg"`
	XParam    string                 `json:"x_param"`
	XTraceId  string                 `json:"x_trace_id"`
	XServerIp string                 `json:"x_server_ip"`
	XStat     map[string]interface{} `json:"x_stat"` // 嵌套字段
}

func main() {
	// 定义命令行参数
	levelFlag := flag.String("level", "", "过滤日志级别（如 info/error）")
	moduleFlag := flag.String("module", "", "过滤模块（如 pkg/redis）")
	actionFlag := flag.String("action", "", "过滤操作（如 SET/GET）")
	traceIdFlag := flag.String("trace-id", "", "过滤链路ID")
	regexFlag := flag.String("regex", "", "正则表达式过滤")
	durationFlag := flag.String("duration", "", "耗时过滤（如 '>0.1', '<0.01'）")
	slowFlag := flag.Float64("slow", 0, "慢查询阈值（秒），标黄高亮")
	modeFlag := flag.String("mode", "default", "模式: default(默认)/trace(链路追踪)/stats(统计)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "使用方法: logtool [选项] [日志文件路径]\n")
		fmt.Fprintf(os.Stderr, "支持管道使用: cat log.txt | logtool --module pkg/redis\n")
		fmt.Fprintf(os.Stderr, "        tail -f app.log | logtool --action SET\n")
		fmt.Fprintf(os.Stderr, "        tail -f app.log | logtool --mode stats\n")
		fmt.Fprintf(os.Stderr, "        logtool --mode trace --trace-id xxx log.txt\n")
		fmt.Fprintf(os.Stderr, "选项:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	// 编译正则表达式
	var regexPattern *strings.Builder = nil
	if *regexFlag != "" {
		regexPattern = &strings.Builder{}
		regexPattern.WriteString(*regexFlag)
	}

	// 读取输入（支持文件/管道/stdin）
	var scanner *bufio.Scanner
	if flag.NArg() > 0 {
		// 读取指定日志文件
		filePath := flag.Arg(0)
		file, err := os.Open(filePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "打开文件失败: %v\n", err)
			os.Exit(1)
		}
		defer file.Close()
		scanner = bufio.NewScanner(file)
	} else {
		// 从标准输入读取（管道）
		scanner = bufio.NewScanner(os.Stdin)
	}

	// 根据模式选择处理方式
	switch *modeFlag {
	case "stats":
		processStatsMode(scanner, *levelFlag, *moduleFlag, *actionFlag, *regexFlag, *durationFlag)
		return
	case "trace":
		if *traceIdFlag == "" {
			fmt.Fprintln(os.Stderr, "链路追踪模式需要指定 --trace-id")
			os.Exit(1)
		}
		processTraceMode(scanner, *traceIdFlag, *levelFlag, *moduleFlag, *actionFlag)
		return
	}

	// 默认模式：逐行解析日志
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}

		// 解析JSON
		var entry LogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			// 非JSON日志行标黄提示，继续解析下一行
			yellow := color.New(color.FgYellow).SprintFunc()
			fmt.Printf("%s 解析失败: %s\n", yellow("[WARN]"), err)
			continue
		}

		// 应用过滤规则
		if !filterEntry(entry, *levelFlag, *moduleFlag, *actionFlag, *traceIdFlag, *regexFlag, *durationFlag) {
			continue
		}

		// 格式化输出日志（传递慢查询阈值）
		printFormattedEntry(entry, *slowFlag)
		fmt.Println("--------------------------------------------------") // 分隔线
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "读取日志失败: %v\n", err)
		os.Exit(1)
	}
}

// filterEntry 过滤日志条目
func filterEntry(entry LogEntry, level, module, action, traceId, regex, duration string) bool {
	// 级别过滤
	if level != "" && entry.XLevel != level {
		return false
	}
	// 模块过滤（支持模糊匹配，如输入redis匹配所有包含redis的模块）
	if module != "" && !strings.Contains(entry.XModule, module) {
		return false
	}
	// 操作过滤
	if action != "" && (entry.XAction == nil || !strings.Contains(*entry.XAction, action)) {
		return false
	}
	// 链路ID过滤
	if traceId != "" && entry.XTraceId != traceId {
		return false
	}
	// 正则表达式过滤
	if regex != "" {
		if !strings.Contains(getFullLogLine(entry), regex) {
			return false
		}
	}
	// 耗时过滤
	if duration != "" && entry.XDuration != nil {
		op := string(duration[0])
		value, err := strconv.ParseFloat(duration[1:], 64)
		if err == nil {
			switch op {
			case ">":
				if !(*entry.XDuration > value) {
					return false
				}
			case "<":
				if !(*entry.XDuration < value) {
					return false
				}
			case "=":
				if !(*entry.XDuration == value) {
					return false
				}
			}
		}
	}
	return true
}

// getFullLogLine 获取完整日志行用于正则匹配
func getFullLogLine(entry LogEntry) string {
	var line strings.Builder
	if entry.XAction != nil {
		line.WriteString(*entry.XAction)
	}
	if entry.XError != "" {
		line.WriteString(entry.XError)
	}
	if entry.XMsg != "" {
		line.WriteString(entry.XMsg)
	}
	if entry.XParam != "" {
		line.WriteString(entry.XParam)
	}
	return line.String()
}

// printFormattedEntry 格式化输出日志（带高亮）
func printFormattedEntry(entry LogEntry, slowThreshold float64) {
	// 定义颜色函数
	red := color.New(color.FgRed).SprintFunc()
	green := color.New(color.FgGreen).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	blue := color.New(color.FgBlue).SprintFunc()
	cyan := color.New(color.FgCyan).SprintFunc()

	// 1. 基础信息（时间+级别+模块）
	levelStr := entry.XLevel
	if entry.XLevel == "log.error" {
		levelStr = red(entry.XLevel)
	} else if entry.XLevel == "log.info" {
		levelStr = green(entry.XLevel)
	}
	fmt.Printf("%s | %s | %s\n", cyan(entry.XDate), levelStr, blue(entry.XModule))

	// 2. 操作信息（如果有）
	if entry.XAction != nil {
		fmt.Printf("操作: %s\n", *entry.XAction)
	}

	// 3. 耗时信息（如果有，根据阈值标黄）
	if entry.XDuration != nil {
		durStr := strconv.FormatFloat(*entry.XDuration, 'f', 6, 64) + "s"
		threshold := 0.1
		if slowThreshold > 0 {
			threshold = slowThreshold
		}
		if *entry.XDuration > threshold {
			durStr = yellow(durStr)
			if slowThreshold > 0 {
				fmt.Printf("耗时: %s [慢查询 >%.2fs]\n", durStr, threshold)
			} else {
				fmt.Printf("耗时: %s\n", durStr)
			}
		} else {
			fmt.Printf("耗时: %s\n", durStr)
		}
	}

	// 4. 错误信息（如果有）
	if entry.XError != "" {
		fmt.Printf("错误: %s\n", red(entry.XError))
	}

	// 5. 参数信息（如果有）
	if entry.XParam != "" {
		fmt.Printf("参数: %s\n", entry.XParam)
	}

	// 6. 业务消息（长内容换行展示）
	if entry.XMsg != "" {
		msg := entry.XMsg
		// 如果消息包含长列表（如userIds），换行展示
		if strings.Contains(msg, "userIds:[") {
			parts := strings.SplitN(msg, "userIds:[", 2)
			if len(parts) == 2 {
				ids := strings.TrimSuffix(parts[1], "]")
				idList := strings.Split(ids, " ")
				fmt.Printf("消息: %suserIds:\n", parts[0])
				// 每行显示5个ID，避免过长
				for i := 0; i < len(idList); i += 5 {
					end := i + 5
					if end > len(idList) {
						end = len(idList)
					}
					fmt.Printf("  %s\n", strings.Join(idList[i:end], " "))
				}
			} else {
				fmt.Printf("消息: %s\n", msg)
			}
		} else {
			fmt.Printf("消息: %s\n", msg)
		}
	}

	// 7. 链路ID（如果有）
	if entry.XTraceId != "" {
		fmt.Printf("TraceID: %s\n", yellow(entry.XTraceId))
	}
}

// TraceContext 链路追踪上下文
type TraceContext struct {
	TraceID      string
	Entries      []LogEntry
	StartTime    time.Time
	EndTime      time.Time
	TotalDuration float64
}

// processTraceMode 链路追踪模式
func processTraceMode(scanner *bufio.Scanner, traceId, level, module, action string) {
	red := color.New(color.FgRed).SprintFunc()
	green := color.New(color.FgGreen).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	cyan := color.New(color.FgCyan).SprintFunc()

	var traceContext *TraceContext

	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}

		var entry LogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}

		// 过滤匹配的TraceID
		if entry.XTraceId != traceId {
			continue
		}

		// 应用其他过滤条件
		if level != "" && entry.XLevel != level {
			continue
		}
		if module != "" && !strings.Contains(entry.XModule, module) {
			continue
		}
		if action != "" && (entry.XAction == nil || !strings.Contains(*entry.XAction, action)) {
			continue
		}

		// 初始化链路上下文
		if traceContext == nil {
			traceContext = &TraceContext{
				TraceID: traceId,
				Entries: []LogEntry{},
			}
			// 尝试解析时间
			if entry.XDate != "" {
				if t, err := time.Parse("2006-01-02 15:04:05.999", entry.XDate); err == nil {
					traceContext.StartTime = t
				}
			}
		}
		traceContext.Entries = append(traceContext.Entries, entry)
	}

	if traceContext == nil || len(traceContext.Entries) == 0 {
		fmt.Printf("%s 未找到 TraceID: %s\n", yellow("[INFO]"), traceId)
		return
	}

	// 计算结束时间和总耗时
	if traceContext.StartTime.IsZero() && len(traceContext.Entries) > 0 {
		if lastEntry := traceContext.Entries[len(traceContext.Entries)-1]; lastEntry.XDuration != nil {
			traceContext.TotalDuration = *lastEntry.XDuration
		}
	}

	// 输出链路追踪报告
	fmt.Println(cyan("=================================================="))
	fmt.Printf("%s 链路追踪报告\n", green("[TRACE]"))
	fmt.Printf("TraceID: %s\n", yellow(traceContext.TraceID))
	fmt.Printf("日志条目数: %d\n", len(traceContext.Entries))
	if traceContext.TotalDuration > 0 {
		fmt.Printf("总耗时: %s\n", yellow(fmt.Sprintf("%.6fs", traceContext.TotalDuration)))
	}
	fmt.Println(cyan("=================================================="))
	fmt.Println()

	// 按时间顺序输出所有日志
	for i, entry := range traceContext.Entries {
		fmt.Printf(cyan("[%d] ")+"%s | %s | %s\n", i+1,
			entry.XDate, green(entry.XLevel), entry.XModule)
		if entry.XAction != nil {
			fmt.Printf("  操作: %s\n", *entry.XAction)
		}
		if entry.XDuration != nil {
			fmt.Printf("  耗时: %s\n", fmt.Sprintf("%.6fs", *entry.XDuration))
		}
		if entry.XError != "" {
			fmt.Printf("  错误: %s\n", red(entry.XError))
		}
		fmt.Println()
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "读取失败: %v\n", err)
	}
}

// StatsContext 统计上下文
type StatsContext struct {
	mu             sync.Mutex
	TotalCount     int
	ErrorCount     int
	SlowCount      int
	TotalDuration  float64
	ModuleCount    map[string]int
	ActionCount    map[string]int
	StartTime      time.Time
}

// processStatsMode 统计模式
func processStatsMode(scanner *bufio.Scanner, level, module, action, regex, duration string) {
	red := color.New(color.FgRed).SprintFunc()
	green := color.New(color.FgGreen).SprintFunc()
	yellow := color.New(color.FgYellow).SprintFunc()
	cyan := color.New(color.FgCyan).SprintFunc()

	stats := &StatsContext{
		ModuleCount: make(map[string]int),
		ActionCount: make(map[string]int),
		StartTime:   time.Now(),
	}

	// 定期输出统计（用于 tail -f 实时监控）
	done := make(chan bool)
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				stats.mu.Lock()
				printStats(stats, green, yellow, cyan, red)
				stats.mu.Unlock()
			}
		}
	}()

	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}

		var entry LogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}

		// 应用过滤条件
		if level != "" && entry.XLevel != level {
			continue
		}
		if module != "" && !strings.Contains(entry.XModule, module) {
			continue
		}
		if action != "" && (entry.XAction == nil || !strings.Contains(*entry.XAction, action)) {
			continue
		}
		if regex != "" && !strings.Contains(getFullLogLine(entry), regex) {
			continue
		}
		if duration != "" && entry.XDuration != nil {
			op := string(duration[0])
			value, err := strconv.ParseFloat(duration[1:], 64)
			if err == nil {
				switch op {
				case ">":
					if !(*entry.XDuration > value) {
						continue
					}
				case "<":
					if !(*entry.XDuration < value) {
						continue
					}
				}
			}
		}

		// 更新统计
		stats.mu.Lock()
		stats.TotalCount++
		if entry.XLevel == "log.error" {
			stats.ErrorCount++
		}
		if entry.XDuration != nil && *entry.XDuration > 0.1 {
			stats.SlowCount++
		}
		if entry.XDuration != nil {
			stats.TotalDuration += *entry.XDuration
		}
		if entry.XModule != "" {
			stats.ModuleCount[entry.XModule]++
		}
		if entry.XAction != nil {
			stats.ActionCount[*entry.XAction]++
		}
		stats.mu.Unlock()
	}

	// 停止定时器并输出最终统计
	close(done)
	stats.mu.Lock()
	printStats(stats, green, yellow, cyan, red)
	fmt.Println(cyan("统计完成"))
	stats.mu.Unlock()

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "读取失败: %v\n", err)
	}
}

// printStats 打印统计信息
func printStats(stats *StatsContext, green, yellow, cyan, red func(...interface{}) string) {
	elapsed := time.Since(stats.StartTime).Seconds()
	var qps float64
	if elapsed > 0 {
		qps = float64(stats.TotalCount) / elapsed
	}
	var avgDuration float64
	if stats.TotalCount > 0 {
		avgDuration = stats.TotalDuration / float64(stats.TotalCount)
	}
	var errorRate float64
	if stats.TotalCount > 0 {
		errorRate = float64(stats.ErrorCount) / float64(stats.TotalCount) * 100
	}

	fmt.Println(cyan("========================================"))
	fmt.Printf("%s 实时统计 (运行 %.1fs)\n", green("[STATS]"), elapsed)
	fmt.Printf("总日志数: %d | QPS: %.1f | 错误率: %.2f%%\n",
		stats.TotalCount, qps, errorRate)
	fmt.Printf("慢查询: %d | 平均耗时: %.4fs\n",
		stats.SlowCount, avgDuration)
	fmt.Println(cyan("----------------------------------------"))

	// 显示Top 5模块
	if len(stats.ModuleCount) > 0 {
		fmt.Println(cyan("Top 模块:"))
		modules := make([]string, 0, len(stats.ModuleCount))
		for k := range stats.ModuleCount {
			modules = append(modules, k)
		}
		sort.Slice(modules, func(i, j int) bool {
			return stats.ModuleCount[modules[i]] > stats.ModuleCount[modules[j]]
		})
		for i := 0; i < len(modules) && i < 5; i++ {
			m := modules[i]
			fmt.Printf("  %s: %d\n", m, stats.ModuleCount[m])
		}
	}

	// 显示Top 5操作
	if len(stats.ActionCount) > 0 {
		fmt.Println(cyan("Top 操作:"))
		actions := make([]string, 0, len(stats.ActionCount))
		for k := range stats.ActionCount {
			actions = append(actions, k)
		}
		sort.Slice(actions, func(i, j int) bool {
			return stats.ActionCount[actions[i]] > stats.ActionCount[actions[j]]
		})
		for i := 0; i < len(actions) && i < 5; i++ {
			a := actions[i]
			// 截断过长的操作
			if len(a) > 50 {
				a = a[:50] + "..."
			}
			fmt.Printf("  %s: %d\n", a, stats.ActionCount[a])
		}
	}

	fmt.Println(cyan("========================================"))
}
