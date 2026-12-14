package connectivity

import "errors"

// ErrHostAlreadyRunning is returned when another process already holds the
// identity's Sonar Connect host lock.
var ErrHostAlreadyRunning = errors.New("Sonar Connect host is already running for this identity")
