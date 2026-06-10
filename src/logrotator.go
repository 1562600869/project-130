package main

import (
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

const (
	// 默认日志文件大小阈值：5MB
	defaultMaxSize = 5 * 1024 * 1024
	// 默认日志目录
	defaultLogDir = "/var/log"
)

// LogRotator 负责日志轮转和压缩
type LogRotator struct {
	LogDir    string
	MaxSize   int64
	DryRun    bool
	Recursive bool
}

// NewLogRotator 创建一个新的日志轮转器
func NewLogRotator(logDir string, maxSize int64, dryRun, recursive bool) *LogRotator {
	return &LogRotator{
		LogDir:    logDir,
		MaxSize:   maxSize,
		DryRun:    dryRun,
		Recursive: recursive,
	}
}

// Rotate 执行日志轮转
func (lr *LogRotator) Rotate() error {
	log.Printf("开始扫描日志目录: %s (阈值: %d MB)", lr.LogDir, lr.MaxSize/(1024*1024))

	// 检查目录是否存在
	info, err := os.Stat(lr.LogDir)
	if err != nil {
		return fmt.Errorf("无法访问日志目录 %s: %w", lr.LogDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s 不是目录", lr.LogDir)
	}

	var filesProcessed int
	var filesRotated int
	var totalSaved int64

	// 遍历目录
	err = filepath.Walk(lr.LogDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			log.Printf("警告: 无法访问 %s: %v", path, err)
			return nil
		}

		// 如果不递归，跳过子目录
		if !lr.Recursive && info.IsDir() && path != lr.LogDir {
			return filepath.SkipDir
		}

		// 跳过目录和非 .log 文件
		if info.IsDir() {
			return nil
		}

		if filepath.Ext(path) != ".log" {
			return nil
		}

		filesProcessed++

		// 检查文件大小
		if info.Size() <= lr.MaxSize {
			log.Printf("跳过 %s (大小: %d bytes, 未超过阈值)", path, info.Size())
			return nil
		}

		log.Printf("发现大文件: %s (大小: %d MB)", path, info.Size()/(1024*1024))

		if lr.DryRun {
			log.Printf("[DRY RUN] 将压缩: %s", path)
			filesRotated++
			return nil
		}

		// 执行压缩
		saved, err := lr.compressFile(path)
		if err != nil {
			log.Printf("错误: 压缩 %s 失败: %v", path, err)
			return nil
		}

		totalSaved += saved
		filesRotated++
		log.Printf("已压缩: %s (节省: %d MB)", path, saved/(1024*1024))

		return nil
	})

	if err != nil {
		return fmt.Errorf("遍历目录失败: %w", err)
	}

	log.Printf("处理完成: 扫描 %d 个文件, 轮转 %d 个文件, 节省 %d MB",
		filesProcessed, filesRotated, totalSaved/(1024*1024))

	return nil
}

// compressFile 压缩单个文件并删除原文件
func (lr *LogRotator) compressFile(filePath string) (int64, error) {
	// 生成压缩文件名（带时间戳）
	timestamp := time.Now().Format("20060102-150405")
	gzPath := fmt.Sprintf("%s.%s.gz", filePath, timestamp)

	// 打开源文件
	srcFile, err := os.Open(filePath)
	if err != nil {
		return 0, fmt.Errorf("打开源文件失败: %w", err)
	}
	defer srcFile.Close()

	// 获取原文件大小
	srcInfo, err := srcFile.Stat()
	if err != nil {
		return 0, fmt.Errorf("获取文件信息失败: %w", err)
	}
	originalSize := srcInfo.Size()

	// 创建压缩文件
	dstFile, err := os.Create(gzPath)
	if err != nil {
		return 0, fmt.Errorf("创建压缩文件失败: %w", err)
	}
	defer dstFile.Close()

	// 创建 gzip writer
	gzWriter := gzip.NewWriter(dstFile)
	defer gzWriter.Close()

	// 复制数据
	_, err = io.Copy(gzWriter, srcFile)
	if err != nil {
		return 0, fmt.Errorf("压缩数据失败: %w", err)
	}

	// 确保所有数据写入
	if err := gzWriter.Close(); err != nil {
		return 0, fmt.Errorf("关闭 gzip writer 失败: %w", err)
	}

	if err := dstFile.Close(); err != nil {
		return 0, fmt.Errorf("关闭目标文件失败: %w", err)
	}

	// 获取压缩后文件大小
	dstInfo, err := os.Stat(gzPath)
	if err != nil {
		return 0, fmt.Errorf("获取压缩文件信息失败: %w", err)
	}
	compressedSize := dstInfo.Size()

	// 删除原文件
	if err := os.Remove(filePath); err != nil {
		return 0, fmt.Errorf("删除原文件失败: %w", err)
	}

	saved := originalSize - compressedSize
	return saved, nil
}

func main() {
	// 解析命令行参数
	logDir := flag.String("dir", defaultLogDir, "日志目录路径")
	maxSize := flag.Int64("size", defaultMaxSize, "最大文件大小（字节），超过此大小将被轮转")
	dryRun := flag.Bool("dry-run", false, "仅显示将要执行的操作，不实际执行")
	recursive := flag.Bool("recursive", false, "递归扫描子目录")

	flag.Parse()

	// 打印配置
	fmt.Println("=== Log Rotator ===")
	fmt.Printf("日志目录: %s\n", *logDir)
	fmt.Printf("大小阈值: %d MB\n", *maxSize/(1024*1024))
	fmt.Printf("Dry Run: %v\n", *dryRun)
	fmt.Printf("递归扫描: %v\n", *recursive)
	fmt.Println("==================")

	// 创建轮转器并执行
	rotator := NewLogRotator(*logDir, *maxSize, *dryRun, *recursive)
	if err := rotator.Rotate(); err != nil {
		log.Fatalf("错误: %v", err)
	}
}
