package courier

import (
	"context"
	"strconv"
	"strings"
	"time"

	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// LongRunNotify warns the notify_err email addresses when a run takes much longer than expected.
// The estimate starts at 10 minutes, and adds 20 for timestamps, 240 for training (training2, or
// the older training section), and 20 for speech to text. It is doubled, or for a job submitted
// through SQS cut to 30%. Training is counted even when the dataset already has a model and it is
// skipped, so such a run is warned about later than it could be.
type LongRunNotify struct {
	ctx         context.Context
	request     request.Request
	EstimateMin float64
	Threshold   time.Duration
}

// NewLongRunNotify estimates how long the request's run should take, and sets the Threshold after
// which SendEmail is called.
func NewLongRunNotify(ctx context.Context, request request.Request) LongRunNotify {
	var l LongRunNotify
	l.ctx = ctx
	l.request = request
	var estimateMin float64 = 10.0
	if !request.Timestamps.NoTimestamps {
		estimateMin += 20.0
	}
	if !request.Training.NoTraining || !request.Training2.NoTraining {
		estimateMin += 240.0
	}
	if !request.SpeechToText.NoSpeechToText {
		estimateMin += 20.0
	}
	if l.isVesselJob(request.NotifyOk) {
		estimateMin *= 0.3
	} else {
		estimateMin *= 2.0
	}
	log.Info(ctx, "Process will email if runs over", strconv.FormatFloat(estimateMin, 'f', 0, 64),
		"minutes.")
	l.EstimateMin = estimateMin
	l.Threshold = time.Duration(estimateMin*60.0) * time.Second
	return l
}

// SendEmail tells the notify_err email addresses that the run is still running.
func (l LongRunNotify) SendEmail() {
	recipients := l.emails(l.request.NotifyErr)
	msg := "username: " + l.request.Username + "\n" +
		"dataset_name: " + l.request.DatasetName + "\n" +
		"Has been running for " + strconv.FormatFloat(l.EstimateMin, 'f', 1, 64) + " minutes."
	_ = goMailSendMail(l.ctx, recipients, "Arti: Long Running Job", msg, nil)
}

func (l LongRunNotify) isVesselJob(addresses []string) bool {
	for _, a := range addresses {
		if strings.Contains(a, "sqs/") {
			return true
		}
	}
	return false
}

func (l LongRunNotify) emails(addresses []string) []string {
	var result []string
	for _, a := range addresses {
		if strings.Contains(a, "@") {
			result = append(result, a)
		}
	}
	return result
}
