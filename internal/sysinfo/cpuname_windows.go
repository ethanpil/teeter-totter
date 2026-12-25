package sysinfo

import "golang.org/x/sys/windows/registry"

// cpuModel reads the name directly: gopsutil's cpu.Info fails as a whole when any
// of its firmware or power queries fails.
func cpuModel() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	name, _, err := k.GetStringValue("ProcessorNameString")
	if err != nil {
		return ""
	}
	return name
}
