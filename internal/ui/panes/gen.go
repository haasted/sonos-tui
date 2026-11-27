package panes

import "sync/atomic"

var generations atomic.Int64

// NextGen returns a generation unique across the process, for any chain. A
// message that carries one names its chain alone, so it never reaches the
// wrong receiver. Zero is never returned: it stands for no chain.
func NextGen() int { return int(generations.Add(1)) }
