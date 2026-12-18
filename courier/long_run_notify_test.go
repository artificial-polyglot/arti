package courier

import (
	"context"
	"strings"
	"testing"
	"time"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/request/decode"
	"github.com/artificial-polyglot/arti/request/validate"
)

func TestLongRunNotify(t *testing.T) {
	ctx := context.Background()
	log.SetOutput("stdout")
	const yamlRequest = `is_new: Y
username: Sam_I_Am
dataset_name: Test_Dataset
language_iso: eng
notify_ok: [gary@shortsands.com, sqs/vessel]
notify_err: [gary@shortsands.com, sqs/vessel]
`
	request, status := decode.Decode(ctx, []byte(yamlRequest))
	if status != nil {
		t.Fatal(status)
	}
	errors := validate.ValidateRequest(ctx, &request)
	if len(errors) > 0 {
		t.Fatal(strings.Join(errors, "\n"))
	}
	// Below this belongs in controller to be in production
	notify := NewLongRunNotify(ctx, request)
	done := make(chan struct{})
	go func() {
		select {
		case <-time.After(notify.Threshold):
			notify.SendEmail()
		case <-done:
			// Job completed before threshold - monitoring done
		}
	}()
	// This above belongs in controller to be in production
	time.Sleep(1 * time.Minute)
}

// TestLongRunEstimateTraining2 checks that training2 counts as training in the estimate:
// (10 + 20 timestamps + 240 training + 20 speech to text) * 2.
func TestLongRunEstimateTraining2(t *testing.T) {
	var req request.Request
	req.Training.NoTraining = true
	req.Training2.NumEpochs = 32
	req.NotifyErr = []string{"someone@example.com"}
	notify := NewLongRunNotify(context.Background(), req)
	if notify.EstimateMin != 580.0 {
		t.Errorf("EstimateMin = %v, want 580", notify.EstimateMin)
	}
	req.Training2.NoTraining = true
	notify = NewLongRunNotify(context.Background(), req)
	if notify.EstimateMin != 100.0 {
		t.Errorf("EstimateMin without training = %v, want 100", notify.EstimateMin)
	}
}
