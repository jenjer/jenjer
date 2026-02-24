package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// ─── 공통: 설치 여부 선확인 ──────────────────────────────────────────────────

func checkInstalled() error {
	if !IsPwqualityInstalled() {
		return fmt.Errorf(
			"pam_pwquality 모듈이 설치되어 있지 않습니다 - 암호 복잡도 검사 불가\n" +
				"  Ubuntu/Debian : sudo apt install libpam-pwquality\n" +
				"  RHEL/Rocky    : sudo dnf install libpwquality",
		)
	}
	return nil
}

// ─── status ──────────────────────────────────────────────────────────────────

func runStatus() error {
	osInfo, _ := detectOS()
	pamPath := osInfo.PAMPasswordPath()

	fmt.Println("=== 시스템 정보 ===")
	fmt.Printf("OS        : %s\n", osInfo.String())
	fmt.Printf("PAM 파일  : %s\n", pamPath)
	fmt.Printf("설정 파일 : %s\n\n", osInfo.ConfigPath())

	fmt.Println("=== PAM 모듈 상태 ===")
	if !IsPwqualityInstalled() {
		fmt.Println("  ✗ pam_pwquality 미설치 - 암호 복잡도 검사 불가")
		fmt.Println("    Ubuntu/Debian : sudo apt install libpam-pwquality")
		fmt.Println("    RHEL/Rocky    : sudo dnf install libpwquality")
		return nil
	}
	fmt.Println("  ✓ pam_pwquality 설치됨")

	if IsPAMRegistered(pamPath) {
		fmt.Printf("  ✓ PAM 등록됨 - 동작 가능\n")
	} else {
		fmt.Printf("  ✗ PAM 미등록 - set/apply 실행 시 자동 등록됩니다\n")
	}

	fmt.Println("\n=== 현재 활성 설정 ===")
	cfg, err := LoadConfig(osInfo.ConfigPath())
	if err != nil {
		return err
	}
	all := cfg.GetAll()
	if len(all) == 0 {
		fmt.Println("  (설정된 값 없음 - 시스템 기본값 사용 중)")
	} else {
		printSortedMap(all)
	}

	return nil
}

func printSortedMap(m map[string]string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-20s = %s\n", k, m[k])
	}
}

// ─── get ─────────────────────────────────────────────────────────────────────

func runGet(args []string) error {
	if err := checkInstalled(); err != nil {
		return err
	}
	osInfo, _ := detectOS()
	cfg, err := LoadConfig(osInfo.ConfigPath())
	if err != nil {
		return err
	}
	all := cfg.GetAll()

	if len(args) == 0 {
		if len(all) == 0 {
			fmt.Println("(설정된 값 없음)")
			return nil
		}
		printSortedMap(all)
		return nil
	}

	key := args[0]
	val, ok := all[key]
	if !ok {
		fmt.Printf("%s: (설정 없음)\n", key)
		return nil
	}
	fmt.Printf("%s = %s\n", key, val)
	return nil
}

// ─── set ─────────────────────────────────────────────────────────────────────

func runSet(args []string) error {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	const unset = -9999
	minlen    := fs.Int("minlen",    unset, "최소 암호 길이")
	minclass  := fs.Int("minclass",  unset, "필수 문자 종류 수 (0~4)")
	dcredit   := fs.Int("dcredit",   unset, "숫자 크레딧 (-N: 최소N개 필수)")
	ucredit   := fs.Int("ucredit",   unset, "대문자 크레딧 (-N: 최소N개 필수)")
	lcredit   := fs.Int("lcredit",   unset, "소문자 크레딧 (-N: 최소N개 필수)")
	ocredit   := fs.Int("ocredit",   unset, "특수문자 크레딧 (-N: 최소N개 필수)")
	retry     := fs.Int("retry",     unset, "암호 입력 재시도 횟수")
	maxrepeat := fs.Int("maxrepeat", unset, "연속 반복 문자 최대 허용 수")
	difok     := fs.Int("difok",     unset, "이전 암호와 달라야 할 문자 수")
	dryRun    := fs.Bool("dry-run",  false, "실제 변경 없이 변경 내용만 출력")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if !*dryRun {
		if err := checkInstalled(); err != nil {
			return err
		}
	}

	type kv struct {
		key string
		val *int
	}
	candidates := []kv{
		{"minlen", minlen}, {"minclass", minclass},
		{"dcredit", dcredit}, {"ucredit", ucredit},
		{"lcredit", lcredit}, {"ocredit", ocredit},
		{"retry", retry}, {"maxrepeat", maxrepeat}, {"difok", difok},
	}

	settings := map[string]string{}
	for _, c := range candidates {
		if *c.val != unset {
			settings[c.key] = strconv.Itoa(*c.val)
		}
	}

	if len(settings) == 0 {
		fmt.Println("변경할 설정이 없습니다. pwcheck set --help 로 사용법을 확인하세요.")
		return nil
	}

	if *dryRun {
		fmt.Println("[DRY-RUN] 적용될 설정:")
		for k, v := range settings {
			fmt.Printf("  %s = %s\n", k, v)
		}
		fmt.Println("\n[DRY-RUN] 실제 파일은 변경되지 않았습니다.")
		return nil
	}

	return applySettings(settings)
}

// ─── apply (프리셋) ──────────────────────────────────────────────────────────

func runApply(args []string) error {
	if err := checkInstalled(); err != nil {
		return err
	}
	if len(args) == 0 {
		return fmt.Errorf("프리셋을 지정하세요: basic / strong / strict")
	}

	type kv struct{ k, v string }
	var pairs []kv

	switch args[0] {
	case "basic":
		pairs = []kv{
			{"minlen", "8"}, {"dcredit", "-1"},
			{"ucredit", "-1"}, {"lcredit", "-1"}, {"retry", "3"},
		}
	case "strong":
		pairs = []kv{
			{"minlen", "12"}, {"dcredit", "-1"}, {"ucredit", "-1"},
			{"lcredit", "-1"}, {"ocredit", "-1"}, {"retry", "3"}, {"difok", "3"},
		}
	case "strict":
		pairs = []kv{
			{"minlen", "16"}, {"dcredit", "-1"}, {"ucredit", "-1"},
			{"lcredit", "-1"}, {"ocredit", "-1"}, {"minclass", "4"},
			{"maxrepeat", "2"}, {"retry", "3"}, {"difok", "5"},
		}
	default:
		return fmt.Errorf("알 수 없는 프리셋: %s (basic/strong/strict 중 선택)", args[0])
	}

	settings := map[string]string{}
	for _, p := range pairs {
		settings[p.k] = p.v
	}

	fmt.Printf("[%s] 프리셋 적용 중...\n", args[0])
	return applySettings(settings)
}

// ─── validate ────────────────────────────────────────────────────────────────

func runValidate() error {
	if err := checkInstalled(); err != nil {
		return err
	}
	osInfo, _ := detectOS()
	cfg, err := LoadConfig(osInfo.ConfigPath())
	if err != nil {
		return err
	}
	errs := cfg.Validate()
	if len(errs) == 0 {
		fmt.Println("✓ 모든 설정값이 유효합니다.")
		return nil
	}
	fmt.Println("설정값 오류:")
	for _, e := range errs {
		fmt.Printf("  ✗ %s\n", e)
	}
	return fmt.Errorf("%d개의 오류가 있습니다", len(errs))
}

// ─── 설정 적용 ───────────────────────────────────────────────────────────────

func applySettings(settings map[string]string) error {
	osInfo, _ := detectOS()
	pamPath := osInfo.PAMPasswordPath()
	cfgPath := osInfo.ConfigPath()

	// PAM 미등록이면 자동 추가
	if !IsPAMRegistered(pamPath) {
		fmt.Printf("  pam_pwquality 미등록 → %s 에 자동 추가\n", pamPath)
		if err := EnsurePAMRegistered(pamPath); err != nil {
			return err
		}
	}

	// pwquality.conf 수정
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return err
	}
	for k, v := range settings {
		old, had := cfg.Get(k)
		cfg.Set(k, v)
		if had {
			fmt.Printf("  %s: %s → %s\n", k, old, v)
		} else {
			fmt.Printf("  %s: %s\n", k, v)
		}
	}

	if errs := cfg.Validate(); len(errs) > 0 {
		for _, e := range errs {
			fmt.Printf("  ✗ %s\n", e)
		}
		return fmt.Errorf("유효하지 않은 설정값이 있습니다")
	}

	if err := cfg.Save(); err != nil {
		return fmt.Errorf("저장 실패: %w", err)
	}

	fmt.Printf("\n✓ 설정 저장 완료: %s\n", cfgPath)
	return nil
}

var _ = strings.Contains
