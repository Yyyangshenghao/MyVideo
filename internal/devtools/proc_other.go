//go:build !darwin && !linux && !windows

package devtools

import "time"

func processMemory() (resident, footprint uint64) { return 0, 0 }

func processCPU() time.Duration { return 0 }
