package main

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"
)

func runRestore(args []string) error {
	osInfo, _ := detectOS()
	pamPath := osInfo.PAMPasswordPath()

	targets := []restoreTarget{
		{osInfo.ConfigPath(), "pwquality.conf"},
		{pamPath, "PAM 파일"},
	}

	allBackups := collectBackups(targets)

	if len(allBackups) == 0 {
		fmt.Println("복원 가능한 백업이 없습니다.")
		fmt.Println("(set / apply 실행 시 자동으로 백업이 생성됩니다)")
		return nil
	}

	if len(args) == 0 {
		return listAndChoose(allBackups)
	}

	return restoreByTimestamp(allBackups, args[0])
}

type restoreTarget struct {
	original string
	label    string
}

func collectBackups(targets []restoreTarget) []backupEntry {
	var entries []backupEntry
	seen := map[string]bool{}

	for _, t := range targets {
		dir, prefix := dirAndFile(t.original)
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			name := f.Name()
			bakPrefix := prefix + ".bak."
			if !strings.HasPrefix(name, bakPrefix) {
				continue
			}
			ts := name[len(bakPrefix):]
			if ts == "" {
				continue
			}
			key := t.original + "|" + ts
			if seen[key] {
				continue
			}
			seen[key] = true
			entries = append(entries, backupEntry{
				timestamp:  ts,
				original:   t.original,
				backupPath: dir + "/" + name,
				label:      t.label,
			})
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].timestamp == entries[j].timestamp {
			return entries[i].label < entries[j].label
		}
		return entries[i].timestamp > entries[j].timestamp
	})
	return entries
}

type backupEntry struct {
	timestamp  string
	original   string
	backupPath string
	label      string
}

func listAndChoose(entries []backupEntry) error {
	fmt.Println("=== 복원 가능한 백업 목록 ===")
	fmt.Printf("  %-5s  %-20s  %-15s  %s\n", "번호", "타임스탬프", "대상", "백업 파일")
	fmt.Println("  " + strings.Repeat("-", 70))
	for i, e := range entries {
		fmt.Printf("  %-5d  %-20s  %-15s  %s\n", i+1, formatTS(e.timestamp), e.label, e.backupPath)
	}

	fmt.Println("\n복원할 번호를 입력하세요 (취소: 0 또는 Enter):")
	fmt.Print("> ")

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Scan()
	input := strings.TrimSpace(scanner.Text())

	if input == "" || input == "0" {
		fmt.Println("취소했습니다.")
		return nil
	}

	var idx int
	if _, err := fmt.Sscanf(input, "%d", &idx); err != nil || idx < 1 || idx > len(entries) {
		return fmt.Errorf("잘못된 번호입니다: %s", input)
	}

	return doRestore(entries[idx-1])
}

func restoreByTimestamp(entries []backupEntry, ts string) error {
	var matched []backupEntry
	for _, e := range entries {
		if e.timestamp == ts {
			matched = append(matched, e)
		}
	}
	if len(matched) == 0 {
		return fmt.Errorf("타임스탬프 %s 에 해당하는 백업이 없습니다", ts)
	}
	fmt.Printf("타임스탬프 [%s] 백업으로 복원합니다:\n", ts)
	for _, e := range matched {
		if err := doRestore(e); err != nil {
			return err
		}
	}
	return nil
}

func doRestore(e backupEntry) error {
	if err := backupFile(e.original); err != nil {
		return fmt.Errorf("현재 파일 백업 실패: %w", err)
	}
	data, err := os.ReadFile(e.backupPath)
	if err != nil {
		return fmt.Errorf("백업 파일 읽기 실패: %w", err)
	}
	tmpPath := e.original + ".restore.tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("임시 파일 쓰기 실패: %w", err)
	}
	if err := os.Rename(tmpPath, e.original); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("파일 교체 실패: %w", err)
	}
	fmt.Printf("  ✓ [%s] %s → %s 복원 완료\n", e.timestamp, e.backupPath, e.original)
	return nil
}

func dirAndFile(path string) (string, string) {
	idx := strings.LastIndex(path, "/")
	if idx == -1 {
		return ".", path
	}
	return path[:idx], path[idx+1:]
}

func formatTS(ts string) string {
	if len(ts) != 15 {
		return ts
	}
	return fmt.Sprintf("%s-%s-%s %s:%s:%s",
		ts[0:4], ts[4:6], ts[6:8],
		ts[9:11], ts[11:13], ts[13:15],
	)
}
