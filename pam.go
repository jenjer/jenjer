package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

var soSearchPaths = []string{
	"/lib/security",
	"/lib/x86_64-linux-gnu/security",
	"/lib/aarch64-linux-gnu/security",
	"/lib64/security",
	"/usr/lib/security",
	"/usr/lib64/security",
	"/usr/lib/x86_64-linux-gnu/security",
}

// IsPwqualityInstalled는 pam_pwquality.so 파일 존재 여부로 설치 확인
func IsPwqualityInstalled() bool {
	for _, dir := range soSearchPaths {
		if _, err := os.Stat(dir + "/pam_pwquality.so"); err == nil {
			return true
		}
	}
	return false
}

// IsPAMRegistered는 PAM 파일에 pam_pwquality 가 활성화되어 있는지 확인
func IsPAMRegistered(pamPath string) bool {
	data, err := os.ReadFile(pamPath)
	if err != nil {
		return false
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "#") && strings.Contains(line, "pam_pwquality.so") {
			return true
		}
	}
	return false
}

// EnsurePAMRegistered는 PAM 파일에 pam_pwquality 줄이 없으면 자동 추가
func EnsurePAMRegistered(pamPath string) error {
	if IsPAMRegistered(pamPath) {
		return nil
	}

	if err := backupFile(pamPath); err != nil {
		return fmt.Errorf("PAM 파일 백업 실패: %w", err)
	}

	data, err := os.ReadFile(pamPath)
	if err != nil {
		return fmt.Errorf("PAM 파일 읽기 실패: %w", err)
	}

	newLine := "password\trequisite\t\tpam_pwquality.so retry=3"
	lines := strings.Split(string(data), "\n")
	result := make([]string, 0, len(lines)+1)
	inserted := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, "pam_unix.so") {
			result = append(result, newLine)
			inserted = true
		}
		result = append(result, line)
	}
	if !inserted {
		result = append(result, newLine)
	}

	tmpPath := pamPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(strings.Join(result, "\n")), 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, pamPath)
}

func backupFile(path string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	ts := time.Now().Format("20060102_150405")
	return os.WriteFile(path+".bak."+ts, data, 0644)
}
