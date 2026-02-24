package main

import (
	"bufio"
	"os"
	"strings"
)

type OSFamily string

const (
	OSFamilyDebian OSFamily = "debian"
	OSFamilyRHEL   OSFamily = "rhel"
	OSFamilyUnknown OSFamily = "unknown"
)

type OSInfo struct {
	ID       string
	Name     string
	Family   OSFamily
	Version  string
}

func detectOS() (*OSInfo, error) {
	info := &OSInfo{}

	file, err := os.Open("/etc/os-release")
	if err != nil {
		// fallback
		return &OSInfo{ID: "unknown", Family: OSFamilyUnknown}, nil
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	fields := map[string]string{}
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "=") {
			parts := strings.SplitN(line, "=", 2)
			key := strings.TrimSpace(parts[0])
			val := strings.Trim(strings.TrimSpace(parts[1]), `"`)
			fields[key] = val
		}
	}

	info.ID = strings.ToLower(fields["ID"])
	info.Name = fields["NAME"]
	info.Version = fields["VERSION_ID"]

	idLike := strings.ToLower(fields["ID_LIKE"])

	switch {
	case info.ID == "ubuntu" || info.ID == "debian" ||
		info.ID == "gooroom" || info.ID == "harmonica" ||
		strings.Contains(idLike, "ubuntu") || strings.Contains(idLike, "debian"):
		info.Family = OSFamilyDebian
	case info.ID == "rhel" || info.ID == "rocky" || info.ID == "centos" ||
		info.ID == "almalinux" || info.ID == "fedora" ||
		strings.Contains(idLike, "rhel") || strings.Contains(idLike, "fedora"):
		info.Family = OSFamilyRHEL
	default:
		info.Family = OSFamilyUnknown
	}

	return info, nil
}

func (o *OSInfo) String() string {
	return o.Name + " (" + o.ID + " / " + string(o.Family) + " family)"
}

func (o *OSInfo) ConfigPath() string {
	// 모든 배포판 공통 경로
	return "/etc/security/pwquality.conf"
}

func (o *OSInfo) PAMPasswordPath() string {
	switch o.Family {
	case OSFamilyDebian:
		return "/etc/pam.d/common-password"
	case OSFamilyRHEL:
		return "/etc/pam.d/system-auth"
	default:
		return "/etc/pam.d/common-password"
	}
}
