package request

import "testing"

func TestRunDescription(t *testing.T) {
	env := map[string]string{"ARTI_VERSION": "v0.1.166", "RUNPOD_POD_ID": "abc123"}
	run := Run{Platform: "runpod_pod", Customer: "dev", Image: "garyngriswold/arti2:v0.1.166", GPU: "NVIDIA RTX PRO 6000", TimeoutMinutes: 1000}
	got := RunDescription(run, func(k string) string { return env[k] })
	want := "Run: arti=v0.1.166 platform=runpod_pod customer=dev image=garyngriswold/arti2:v0.1.166 gpu=NVIDIA RTX PRO 6000 timeout_minutes=1000 pod=abc123"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := RunDescription(Run{}, func(string) string { return "" }); got != "Run: arti=unknown (not a built image)" {
		t.Errorf("empty: %s", got)
	}
}
