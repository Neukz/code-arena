package worker

import "time"

// SetHeartbeatInterval lets tests use a short heartbeat interval.
func SetHeartbeatInterval(p *Processor, d time.Duration) {
	p.heartbeatInterval = d
}
