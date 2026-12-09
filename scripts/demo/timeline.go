package main

// T is the script, in seconds. Scene 1 copies a sign-in code on Android
// and pastes it on a Mac. Scene 2 copies an error line on Windows and
// pastes it in a chat on Android. The end goes back to the first frame,
// so that the video loops.
var T = struct {
	s1, s2 [2]float64
	end    float64
	// The phone crosses the stage from s2[0]-0.4 and back from end-0.8.
	swap float64

	// Scene 1: the phone, then the Mac.
	copyTap, shadeDown, tileTap, shadeUp, fly1, click1, paste1, verified float64

	// Scene 2: Windows, then the phone.
	selStart, selEnd, copy2, fly2, fieldTap, chipTap, sendTap float64
}{
	s1: [2]float64{0, 10.4}, s2: [2]float64{10.4, 21.2},
	end: 21.2, swap: 0.8,

	copyTap: 1.0, shadeDown: 2.2, tileTap: 3.0, shadeUp: 3.4,
	fly1: 3.6, click1: 5.4, paste1: 6.1, verified: 7.0,

	selStart: 11.6, selEnd: 12.5, copy2: 13.0, fly2: 13.3,
	fieldTap: 15.0, chipTap: 16.0, sendTap: 16.9,
}

// flight is how long a clip takes to cross the stage.
const flight = 1.1

const (
	code      = "849217"
	smsText   = "Your AcmeBank sign-in code is 849 217. It expires in 5 minutes."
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
