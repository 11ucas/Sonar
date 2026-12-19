//go:build (!darwin && !windows) || ios

package systemclipboard

type unsupportedBackend struct{}

func defaultBackend() Backend { return unsupportedBackend{} }

func (unsupportedBackend) Supported() bool            { return false }
func (unsupportedBackend) Read() (Observation, error) { return Observation{}, ErrUnsupported }
func (unsupportedBackend) Serial() (int64, error)     { return 0, ErrUnsupported }
func (unsupportedBackend) Write([]string, bool) error { return ErrUnsupported }
func (unsupportedBackend) Clear() error               { return ErrUnsupported }
