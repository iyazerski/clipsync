package main

// T is the script, in seconds. Scene 1 copies a meeting link in Notes on
// one Mac and pastes it in Safari on another. Scene 2 copies an error line
// on Windows and pastes it in a chat on Android. The end goes back to the
// first frame, so that the video loops.
var T = struct {
	s1, s2 [2]float64
	end    float64
	// How long the end takes to go back to scene 1.
	swap float64

	// Scene 1: the MacBook Air, then the MacBook Pro.
	sel1Start, sel1End, copy1, fly1, click1, paste1, enter1, loaded float64

	// Scene 2: Windows, then the phone.
	selStart, selEnd, copy2, fly2, fieldTap, chipTap, sendTap float64
}{
	s1: [2]float64{0, 8.8}, s2: [2]float64{8.8, 19.6},
	end: 19.6, swap: 0.8,

	sel1Start: 1.3, sel1End: 2.1, copy1: 2.6, fly1: 2.9,
	click1: 4.6, paste1: 5.2, enter1: 6.35, loaded: 6.7,

	selStart: 10.0, selEnd: 10.9, copy2: 11.4, fly2: 11.7,
	fieldTap: 13.4, chipTap: 14.4, sendTap: 15.3,
}

// flight is how long a clip takes to cross the stage.
const flight = 1.1

const (
	link      = "meet.acme.com/q4-planning"
	errorLine = "ERROR 502: gateway timeout on prod-api-03 (req_9f41c)"
	askText   = "Can you send the exact error line from staging?"
)

// termLines are the terminal's lines after the prompt, as time, level
// and message. The third line holds errorLine.
var termLines = [][3]string{
	{"09:41:02", "INFO ", "upstream healthcheck ok (14ms)"},
	{"09:41:06", "WARN ", "retrying connection to prod-api-03"},
	{"09:41:08", "", errorLine},
	{"09:41:09", "INFO ", "fallback worker ready"},
}
