/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing CLOCK ADAPTER

  - The only source of wall time for change expiry.
*/
package adapters

import "time"

type SystemClockAdapter struct{}

func (SystemClockAdapter) Now() time.Time { return time.Now().UTC() }

func (c SystemClockAdapter) After(seconds int) time.Time {
	return c.Now().Add(time.Duration(seconds) * time.Second)
}
