package main

import "time"

// Message type constants for wire protocol
const (
	MsgTypeCounter   byte = 0x01
	MsgTypeYjsUpdate byte = 0x02
)

// Server configuration constants
const (
	DefaultPort        = "4433"
	CounterInterval    = 1 * time.Second
	MaxHistorySize     = 1000 // Limit history to prevent unbounded growth
	MaxIncomingStreams = 10000
)
