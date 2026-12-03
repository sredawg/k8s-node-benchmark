package gate

import (
	"encoding/json"
	"fmt"
)

type Verdict string

const (
	Wait Verdict = "wait"
	Pass Verdict = "pass"
	Slow Verdict = "slow"
	Fail Verdict = "fail"
)

type Observation struct {
	Finished bool
	ExitCode int
	Message  string
}

type Decision struct {
	Verdict Verdict
	Score   int
	Reason  string
}

type result struct {
	Score int `json:"score"`
}

func Decide(obs Observation, minScore int) Decision {
	if !obs.Finished {
		return Decision{Verdict: Wait, Reason: "benchmark has not finished"}
	}
	if obs.ExitCode != 0 {
		return Decision{Verdict: Fail, Reason: fmt.Sprintf("benchmark exited with code %d", obs.ExitCode)}
	}

	var r result
	if err := json.Unmarshal([]byte(obs.Message), &r); err != nil {
		return Decision{Verdict: Fail, Reason: fmt.Sprintf("unreadable result: %v", err)}
	}
	if r.Score <= 0 {
		return Decision{Verdict: Fail, Reason: "result has no positive score"}
	}
	if r.Score < minScore {
		return Decision{Verdict: Slow, Score: r.Score, Reason: fmt.Sprintf("score %d is below minimum %d", r.Score, minScore)}
	}
	return Decision{Verdict: Pass, Score: r.Score, Reason: fmt.Sprintf("score %d meets minimum %d", r.Score, minScore)}
}
