package main

import (
	"fmt"
	"os"
)

const usageText = `사용법: pwcheck <명령어> [옵션]

명령어:
  status              현재 OS 정보와 암호 정책 상태 출력
  get [키]            설정값 조회 (키 생략 시 전체 출력)
  set [옵션...]       암호 복잡도 정책 설정
  validate            현재 설정값 유효성 검사
  apply <프리셋>      보안 프리셋 적용 (basic / strong / strict)
  restore             백업 파일 목록 출력 및 복원

예시:
  sudo pwcheck status
  sudo pwcheck get minlen
  sudo pwcheck set --minlen 12 --dcredit -1 --ucredit -1 --ocredit -1
  sudo pwcheck set --minlen 12 --dry-run
  sudo pwcheck apply strong
  sudo pwcheck restore
  sudo pwcheck restore 20240101_120000

외부 라이브러리 없음 - Go 표준 라이브러리만 사용
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usageText)
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "status":
		err = runStatus()
	case "get":
		err = runGet(os.Args[2:])
	case "set":
		err = runSet(os.Args[2:])
	case "validate":
		err = runValidate()
	case "apply":
		err = runApply(os.Args[2:])
	case "restore":
		err = runRestore(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usageText)
	default:
		fmt.Fprintf(os.Stderr, "알 수 없는 명령어: %s\n\n", os.Args[1])
		fmt.Print(usageText)
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "오류: %v\n", err)
		os.Exit(1)
	}
}
