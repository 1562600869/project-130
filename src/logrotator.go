package main

import (
	"compress/gzip"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultMaxSize = 5 * 1024 * 1024 // 5MB
	logExtension   = ".log"
)

func main() {
	logDir := flag.String("dir", "/var/log", "directory to scan for log files")
	maxSize := flag.Int64("max-size", defaultMaxSize, "max file size in bytes before rotation (default 5MB)")
	dryRun := flag.Bool("dry-run", false, "show what would be rotated without actually doing it")
	flag.Parse()

	fmt.Printf("Log Rotator started\n")
	fmt.Printf("  Directory : %s\n", *logDir)
	fmt.Printf("  Max size  : %d bytes (%.2f MB)\n", *maxSize, float64(*maxSize)/(1024*1024))
	fmt.Printf("  Dry run   : %v\n\n", *dryRun)

	rotated, skipped, errors := rotateDir(*logDir, *maxSize, *dryRun)

	fmt.Printf("\nSummary:\n")
	fmt.Printf("  Rotated : %d\n", rotated)
	fmt.Printf("  Skipped : %d\n", skipped)
	fmt.Printf("  Errors  : %d\n", errors)
}

// rotateDir walks the given directory and rotates .log files exceeding maxSize.
func rotateDir(dir string, maxSize int64, dryRun bool) (rotated, skipped, errors int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading directory %s: %v\n", dir, err)
		errors++
		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		if !strings.HasSuffix(strings.ToLower(name), logExtension) {
			continue
		}

		// Skip already-compressed files
		if strings.HasSuffix(name, ".gz") {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			fmt.Fprintf(os.Stderr, "error getting info for %s: %v\n", name, err)
			errors++
			continue
		}

		srcPath := filepath.Join(dir, name)

		if info.Size() <= maxSize {
			fmt.Printf("  SKIP  %s (%d bytes)\n", srcPath, info.Size())
			skipped++
			continue
		}

		if dryRun {
			fmt.Printf("  [DRY] Would rotate %s (%d bytes)\n", srcPath, info.Size())
			rotated++
			continue
		}

		if err := rotateFile(srcPath); err != nil {
			fmt.Fprintf(os.Stderr, "  ERROR rotating %s: %v\n", srcPath, err)
			errors++
			continue
		}

		rotated++
	}

	return
}

// rotateFile compresses the given log file with gzip and removes the original.
func rotateFile(srcPath string) error {
	timestamp := time.Now().Format("20060102-150405")
	dstPath := fmt.Sprintf("%s.%s.gz", srcPath, timestamp)

	srcFile, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer srcFile.Close()

	dstFile, err := os.Create(dstPath)
	if err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	defer dstFile.Close()

	gzWriter, err := gzip.NewWriterLevel(dstFile, gzip.BestCompression)
	if err != nil {
		os.Remove(dstPath)
		return fmt.Errorf("create gzip writer: %w", err)
	}

	gzWriter.Name = filepath.Base(srcPath)
	gzWriter.ModTime = time.Now()

	if _, err := io.Copy(gzWriter, srcFile); err != nil {
		gzWriter.Close()
		os.Remove(dstPath)
		return fmt.Errorf("compress: %w", err)
	}

	if err := gzWriter.Close(); err != nil {
		os.Remove(dstPath)
		return fmt.Errorf("close gzip writer: %w", err)
	}

	if err := dstFile.Sync(); err != nil {
		os.Remove(dstPath)
		return fmt.Errorf("sync destination: %w", err)
	}

	srcFile.Close()

	if err := os.Remove(srcPath); err != nil {
		return fmt.Errorf("remove original: %w", err)
	}

	fmt.Printf("  DONE  %s -> %s\n", srcPath, dstPath)
	return nil
}
