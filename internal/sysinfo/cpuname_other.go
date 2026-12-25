//go:build !windows

package sysinfo

import "github.com/shirou/gopsutil/v4/cpu"

func cpuModel() string {
	info, err := cpu.Info()
	if err != nil || len(info) == 0 {
		return ""
	}
	return info[0].ModelName
}
