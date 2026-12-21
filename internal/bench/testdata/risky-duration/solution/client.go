package settings

import "time"

// DialTimeout is how long the agent waits when connecting out.
func (s Settings) DialTimeout() time.Duration {
	return s.Timeout
}
