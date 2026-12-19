package locations

import "fmt"

const maxUint64 = ^uint64(0)

// MultiplyBytes multiplies a block count by block size, saturating on overflow.
func MultiplyBytes(count, blockSize uint64) uint64 {
	if count == 0 || blockSize == 0 {
		return 0
	}
	if count > maxUint64/blockSize {
		return maxUint64
	}
	return count * blockSize
}

// ClampFreeBytes keeps available bytes within the total capacity.
func ClampFreeBytes(total, free uint64) uint64 {
	if free > total {
		return total
	}
	return free
}

// UsedBytes returns the used portion of a volume's capacity.
func UsedBytes(total, free uint64) uint64 {
	free = ClampFreeBytes(total, free)
	return total - free
}

// FormatBytes renders a byte count for drive capacity labels (base 1024).
func FormatBytes(n uint64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := [...]string{"KB", "MB", "GB", "TB", "PB"}
	value := float64(n)
	idx := -1
	for value >= 1024 && idx < len(units)-1 {
		value /= 1024
		idx++
	}
	switch {
	case value >= 100:
		return fmt.Sprintf("%.0f %s", value, units[idx])
	case value >= 10:
		return fmt.Sprintf("%.1f %s", value, units[idx])
	default:
		return fmt.Sprintf("%.2f %s", value, units[idx])
	}
}
