package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

// PwqualityConfig는 pwquality.conf를 안전하게 읽고 씁니다.
// 주석, 빈 줄, 순서를 모두 보존하며 중복 설정을 방지합니다.
type PwqualityConfig struct {
	path  string
	lines []configLine
}

type configLine struct {
	raw         string      // 원본 줄
	lineType    lineType
	key         string
	value       string
	commented   bool
}

type lineType int

const (
	lineTypeEmpty   lineType = iota
	lineTypeComment
	lineTypeSetting
)

func LoadConfig(path string) (*PwqualityConfig, error) {
	cfg := &PwqualityConfig{path: path}

	// 파일이 없으면 빈 설정으로 시작
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("설정 파일 열기 실패: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		cfg.lines = append(cfg.lines, parseLine(line))
	}

	return cfg, scanner.Err()
}

func parseLine(raw string) configLine {
	trimmed := strings.TrimSpace(raw)

	// 빈 줄
	if trimmed == "" {
		return configLine{raw: raw, lineType: lineTypeEmpty}
	}

	// 주석만 있는 줄 (설정값 없음)
	if strings.HasPrefix(trimmed, "#") {
		body := strings.TrimSpace(trimmed[1:])
		// 주석 처리된 설정인지 확인 (예: # minlen = 8)
		if strings.Contains(body, "=") {
			parts := strings.SplitN(body, "=", 2)
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			if isValidKey(key) {
				return configLine{
					raw:       raw,
					lineType:  lineTypeSetting,
					key:       key,
					value:     val,
					commented: true,
				}
			}
		}
		return configLine{raw: raw, lineType: lineTypeComment}
	}

	// 실제 설정 줄
	if strings.Contains(trimmed, "=") {
		parts := strings.SplitN(trimmed, "=", 2)
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		return configLine{
			raw:      raw,
			lineType: lineTypeSetting,
			key:      key,
			value:    val,
		}
	}

	return configLine{raw: raw, lineType: lineTypeComment}
}

func isValidKey(k string) bool {
	validKeys := []string{
		"minlen", "maxlen", "dcredit", "ucredit", "lcredit", "ocredit",
		"minclass", "maxrepeat", "maxclassrepeat", "maxsequence",
		"gecoscheck", "dictcheck", "usercheck", "usersubstr",
		"enforcing", "retry", "difok", "badwords", "dictpath",
	}
	for _, v := range validKeys {
		if k == v {
			return true
		}
	}
	return false
}

// Get은 현재 설정값을 반환합니다. 주석 처리된 값은 무시합니다.
func (c *PwqualityConfig) Get(key string) (string, bool) {
	for _, l := range c.lines {
		if l.lineType == lineTypeSetting && l.key == key && !l.commented {
			return l.value, true
		}
	}
	return "", false
}

// Set은 키에 값을 멱등적으로 설정합니다.
// - 활성 설정이 있으면 값을 업데이트
// - 주석 처리된 설정이 있으면 주석 해제 후 값 설정
// - 없으면 파일 끝에 추가
// 중복 설정 발생 시 첫 번째만 남기고 나머지 제거
func (c *PwqualityConfig) Set(key, value string) {
	firstIdx := -1
	toRemove := []int{}

	for i, l := range c.lines {
		if l.lineType == lineTypeSetting && l.key == key {
			if firstIdx == -1 {
				firstIdx = i
			} else {
				toRemove = append(toRemove, i)
			}
		}
	}

	// 중복 제거 (뒤에서부터)
	for i := len(toRemove) - 1; i >= 0; i-- {
		idx := toRemove[i]
		c.lines = append(c.lines[:idx], c.lines[idx+1:]...)
	}

	newLine := configLine{
		raw:      fmt.Sprintf("%s = %s", key, value),
		lineType: lineTypeSetting,
		key:      key,
		value:    value,
	}

	if firstIdx != -1 {
		c.lines[firstIdx] = newLine
	} else {
		c.lines = append(c.lines, newLine)
	}
}

// GetAll은 모든 활성 설정을 반환합니다.
func (c *PwqualityConfig) GetAll() map[string]string {
	result := map[string]string{}
	for _, l := range c.lines {
		if l.lineType == lineTypeSetting && !l.commented {
			result[l.key] = l.value
		}
	}
	return result
}

// Save는 백업 후 파일을 저장합니다.
func (c *PwqualityConfig) Save() error {
	// 백업
	if err := c.backup(); err != nil {
		return fmt.Errorf("백업 실패: %w", err)
	}

	// 임시 파일에 먼저 쓰기 (원자적 저장)
	tmpPath := c.path + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("임시 파일 생성 실패: %w", err)
	}

	w := bufio.NewWriter(f)
	for _, l := range c.lines {
		if l.lineType == lineTypeSetting && !l.commented {
			fmt.Fprintf(w, "%s = %s\n", l.key, l.value)
		} else {
			fmt.Fprintf(w, "%s\n", l.raw)
		}
	}

	if err := w.Flush(); err != nil {
		f.Close()
		os.Remove(tmpPath)
		return err
	}
	f.Close()

	// 원자적으로 교체
	return os.Rename(tmpPath, c.path)
}

func (c *PwqualityConfig) backup() error {
	src, err := os.ReadFile(c.path)
	if os.IsNotExist(err) {
		return nil // 파일 없으면 백업 불필요
	}
	if err != nil {
		return err
	}

	ts := time.Now().Format("20060102_150405")
	backupPath := c.path + ".bak." + ts
	return os.WriteFile(backupPath, src, 0644)
}

// Validate는 설정값의 유효성을 검사합니다.
func (c *PwqualityConfig) Validate() []string {
	var errors []string
	all := c.GetAll()

	if v, ok := all["minlen"]; ok {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < 1 || n > 256 {
			errors = append(errors, "minlen: 1~256 사이의 정수여야 합니다")
		}
	}

	for _, credit := range []string{"dcredit", "ucredit", "lcredit", "ocredit"} {
		if v, ok := all[credit]; ok {
			var n int
			if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
				errors = append(errors, credit+": 정수여야 합니다 (음수=최소개수, 양수=크레딧)")
			}
		}
	}

	if v, ok := all["minclass"]; ok {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < 0 || n > 4 {
			errors = append(errors, "minclass: 0~4 사이의 정수여야 합니다")
		}
	}

	if v, ok := all["retry"]; ok {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < 1 {
			errors = append(errors, "retry: 1 이상의 정수여야 합니다")
		}
	}

	return errors
}
