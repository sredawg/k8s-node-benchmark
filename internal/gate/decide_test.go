package gate

import "testing"

func TestDecide(t *testing.T) {
	tests := []struct {
		name      string
		obs       Observation
		minScore  int
		want      Verdict
		wantScore int
	}{
		{
			name:     "still running",
			obs:      Observation{},
			minScore: 1000,
			want:     Wait,
		},
		{
			name:      "score above minimum",
			obs:       Observation{Finished: true, Message: `{"score":1500,"threads":12,"durationSeconds":30}`},
			minScore:  1000,
			want:      Pass,
			wantScore: 1500,
		},
		{
			name:      "score equal to minimum",
			obs:       Observation{Finished: true, Message: `{"score":1000}`},
			minScore:  1000,
			want:      Pass,
			wantScore: 1000,
		},
		{
			name:      "score below minimum",
			obs:       Observation{Finished: true, Message: `{"score":400}`},
			minScore:  1000,
			want:      Slow,
			wantScore: 400,
		},
		{
			name:      "measuring mode accepts any positive score",
			obs:       Observation{Finished: true, Message: `{"score":1}`},
			minScore:  0,
			want:      Pass,
			wantScore: 1,
		},
		{
			name:      "trailing newline from the script",
			obs:       Observation{Finished: true, Message: "{\"score\":1500}\n"},
			minScore:  1000,
			want:      Pass,
			wantScore: 1500,
		},
		{
			name:     "benchmark crashed",
			obs:      Observation{Finished: true, ExitCode: 1},
			minScore: 1000,
			want:     Fail,
		},
		{
			name:     "empty message",
			obs:      Observation{Finished: true},
			minScore: 1000,
			want:     Fail,
		},
		{
			name:     "message is not JSON",
			obs:      Observation{Finished: true, Message: "score=1500"},
			minScore: 1000,
			want:     Fail,
		},
		{
			name:     "zero score",
			obs:      Observation{Finished: true, Message: `{"score":0}`},
			minScore: 0,
			want:     Fail,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Decide(tt.obs, tt.minScore)
			if got.Verdict != tt.want {
				t.Errorf("verdict = %q, want %q (reason: %s)", got.Verdict, tt.want, got.Reason)
			}
			if got.Score != tt.wantScore {
				t.Errorf("score = %d, want %d", got.Score, tt.wantScore)
			}
		})
	}
}
