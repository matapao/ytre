package drivers

import (
	"context"
	"strings"
	"time"
)

// A turn in Codex Cloud goes on there when the program that started it loses
// it. The program then ends without an answer, and refuses the conversation
// for as long as it works. So the turn stays open here: once the conversation
// is free, it is resumed and asked for the rest.

const (
	cloudTries = 6                            // how many times in a row the program may fail for another reason, over about five minutes
	cloudWorks = "already has an active turn" // what the program says of a conversation that still works
	goOn       = "The connection was lost before your answer came. Finish what was asked if anything is left, and give your answer."
)

// cloudPause is how long to wait between tries, doubled after each failure in a row.
var cloudPause = 10 * time.Second

// runCloud runs once until the conversation has answered, failed or been
// stopped. once is one run of the program.
func (h Headless) runCloud(ctx context.Context, once func(Headless) Result) Result {
	told := h.OnSession
	h.OnSession = func(id string) {
		h.Session = id
		if told != nil {
			told(id)
		}
	}
	asked, began := h.Prompt, false
	for failed := 0; ; {
		pause := cloudPause
		res := once(h)
		switch {
		case !res.lost || h.Session == "":
			return res
		case strings.Contains(res.Said, cloudWorks):
			failed = 0 // it wasn't given the message: the same one waits
		default:
			if failed++; failed == cloudTries {
				return res
			}
			pause <<= failed - 1
			h.Prompt = goOn
			if began = began || res.began; !began { // it may or may not have been given the message
				h.Prompt += "\n\nWhat was asked:\n\n" + asked
			}
		}
		select {
		case <-ctx.Done():
			res.Err = "Stopped"
			if ctx.Err() != context.Canceled {
				res.Err = "The driver didn't end in time"
			}
			return res
		case <-time.After(pause):
		}
	}
}
